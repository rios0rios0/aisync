package commands

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
)

const (
	// keptIdentityTimeFormat is the UTC time in the name a replaced identity
	// is kept under, "<file>.old-<time>", the format the dotfiles use for the
	// same file.
	keptIdentityTimeFormat = "20060102T150405Z"
	// aisyncStateDir holds a clone's device-local state, which is never synced.
	aisyncStateDir = ".aisync"
	// gitMetadataDir is git's own directory in a clone.
	gitMetadataDir = ".git"
	// maxListedPaths bounds how many paths one message lists.
	maxListedPaths = 10
	// rekeyProbe is test-encrypted to the new recipients before any file is
	// touched, so a recipient age refuses stops the re-key up front.
	rekeyProbe = "aisync re-key probe"
	// rekeyStagingPrefix starts the name of every file a re-key writes before
	// renaming it into place; random characters follow it.
	rekeyStagingPrefix = ".rekey-"
)

// RekeyOptions are the inputs of [RekeyCommand.Execute].
type RekeyOptions struct {
	// NewIdentityPath is the identity file to move the sync repo to.
	NewIdentityPath string
	// OldIdentityPath is the identity the sync repo is encrypted to now;
	// empty means the configured one.
	OldIdentityPath string
	// Recipients, when set, is the whole new recipient list, instead of the
	// configured one with the old key's recipient replaced by the new one's.
	// The new key's recipient is always part of it.
	Recipients []string
	// DryRun reports what the re-key would change and changes nothing.
	DryRun bool
}

// RekeyResult reports what a re-key changed, or what it would change on a
// dry run.
type RekeyResult struct {
	// IdentityPath is the identity file this device uses.
	IdentityPath string
	// KeptIdentity is where the identity this device used before was kept,
	// or empty when it was not replaced.
	KeptIdentity string
	// Recipients is the recipient list the sync repo is encrypted to afterwards.
	Recipients []string
	// Files counts the files re-encrypted on the sync branch, bundles included.
	Files int
	// Bundles counts the bundles stored under a new name.
	Bundles int
	// AlreadyNew counts the files that already opened with the new key.
	AlreadyNew int
	// Conversations counts the conversations re-encrypted on the transcript
	// branch.
	Conversations int
	// Pushed reports whether the remote received a commit of the sync branch.
	Pushed bool
	// UpToDate reports that the identity the sync repo is encrypted to already
	// is the new key, so there was nothing to do.
	UpToDate bool
}

// rekeyKeys are the identities a re-key moves between.
type rekeyKeys struct {
	// identityPath is the configured identity, which this device switches.
	identityPath string
	oldPath      string
	newPath      string
	oldRecipient string
	newRecipient string
}

// rekeyFile is one age file of the sync branch that a re-key changes.
type rekeyFile struct {
	// from is its slash-separated path relative to the repo root.
	from string
	// to is where it ends up: from itself, or a bundle's new name.
	to   string
	perm fs.FileMode
	// renameOnly marks a bundle already encrypted to the new key that only
	// needs the name the new key gives it.
	renameOnly bool
}

// rekeyPlan is every change a re-key makes to the sync branch, worked out
// before any file is written.
type rekeyPlan struct {
	files      []rekeyFile
	alreadyNew int
	unreadable []string
}

// RekeyCommand moves the sync repo from one age key to another: every file
// encrypted to the old key is decrypted and encrypted to the new recipients,
// bundles and conversations are stored under the names the new key gives
// them, config.yaml lists the new recipients, both branches are pushed, and
// this device switches to the new identity, keeping the old one beside it.
// Every step leaves the repo in a state a second run finishes from.
type RekeyCommand struct {
	configRepo  repositories.ConfigRepository
	gitRepo     repositories.GitRepository
	encryption  repositories.EncryptionService
	bundles     repositories.BundleService
	transcripts repositories.TranscriptService
	now         func() time.Time
}

// NewRekeyCommand creates a new RekeyCommand.
func NewRekeyCommand(
	configRepo repositories.ConfigRepository,
	gitRepo repositories.GitRepository,
	encryption repositories.EncryptionService,
	bundles repositories.BundleService,
	transcripts repositories.TranscriptService,
) *RekeyCommand {
	return &RekeyCommand{
		configRepo:  configRepo,
		gitRepo:     gitRepo,
		encryption:  encryption,
		bundles:     bundles,
		transcripts: transcripts,
		now:         time.Now,
	}
}

// Execute re-keys the sync repo at repoPath, whose config is at configPath.
// It refuses a clone with uncommitted changes other than its own, brings the
// clone up to date, and changes nothing until every age file opens with one
// of the two keys.
func (c *RekeyCommand) Execute(configPath, repoPath string, opts RekeyOptions) (*RekeyResult, error) {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	keys, err := c.resolveKeys(config, opts)
	if err != nil {
		return nil, err
	}
	if keys.oldRecipient == keys.newRecipient {
		return &RekeyResult{
			IdentityPath: keys.identityPath,
			Recipients:   config.Encryption.Recipients,
			UpToDate:     true,
		}, nil
	}
	if err = c.checkPostQuantumPolicy(keys); err != nil {
		return nil, err
	}

	if err = c.gitRepo.Open(repoPath); err != nil {
		return nil, fmt.Errorf("failed to open git repo: %w", err)
	}
	root, err := os.OpenRoot(repoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open the sync repo: %w", err)
	}
	defer root.Close()
	dirs := bundleTargetDirs(config)
	if err = c.checkPendingChanges(root, repoRelative(repoPath, configPath), config, dirs, keys); err != nil {
		return nil, err
	}
	hasRemote := c.gitRepo.HasRemote()
	if hasRemote {
		if err = c.gitRepo.Pull(); err != nil {
			return nil, fmt.Errorf("failed to bring the sync repo up to date with its remote; "+
				"settle that first, then re-key: %w", err)
		}
		if config, err = c.configRepo.Load(configPath); err != nil {
			return nil, fmt.Errorf("failed to load config: %w", err)
		}
		dirs = bundleTargetDirs(config)
	}

	recipients, err := c.newRecipients(config.Encryption.Recipients, keys, opts.Recipients)
	if err != nil {
		return nil, err
	}
	plan, err := c.planRepo(root, dirs, keys)
	if err != nil {
		return nil, err
	}
	result := plan.result(keys, recipients)
	if opts.DryRun {
		result.Conversations, err = c.countConversations(config, repoPath, hasRemote, keys)
		return result, err
	}

	if err = c.rewriteRepo(configPath, root, config, plan, keys, recipients); err != nil {
		return nil, err
	}
	if result.Pushed, err = c.commitAndPush(hasRemote); err != nil {
		return nil, err
	}
	if result.Conversations, err = c.rekeyConversations(config, repoPath, hasRemote, keys, recipients); err != nil {
		return nil, err
	}
	if result.KeptIdentity, err = c.switchIdentity(keys); err != nil {
		return nil, err
	}
	return result, nil
}

// resolveKeys reads the public key of the identity the repo is encrypted to
// now and of the one it moves to.
func (c *RekeyCommand) resolveKeys(config *entities.Config, opts RekeyOptions) (*rekeyKeys, error) {
	if opts.NewIdentityPath == "" {
		return nil, errors.New("the identity file to move to is required (--new-key)")
	}
	keys := &rekeyKeys{
		identityPath: identityFilePath(config.Encryption.Identity),
		newPath:      ExpandHome(opts.NewIdentityPath),
	}
	keys.oldPath = keys.identityPath
	if opts.OldIdentityPath != "" {
		keys.oldPath = ExpandHome(opts.OldIdentityPath)
	}

	var err error
	if keys.newRecipient, err = c.encryption.ExportPublicKey(keys.newPath); err != nil {
		return nil, fmt.Errorf("failed to read the new identity %s: %w", keys.newPath, err)
	}
	if keys.oldRecipient, err = c.encryption.ExportPublicKey(keys.oldPath); err != nil {
		return nil, fmt.Errorf("failed to read %s, the identity the sync repo is encrypted to now "+
			"(name another one with --old-key): %w", keys.oldPath, err)
	}
	return keys, nil
}

// checkPostQuantumPolicy refuses, before the clone is touched, a re-key the
// post-quantum policy would stop midway: to a classic new key when the policy
// refuses to encrypt to one, or from a classic old key when it refuses to
// decrypt what is encrypted to one. Moving from a classic key to a
// post-quantum one takes AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT, which allows
// exactly that.
func (c *RekeyCommand) checkPostQuantumPolicy(keys *rekeyKeys) error {
	newKind := entities.RecipientKind(keys.newRecipient)
	if err := checkClassicEncryption(c.encryption, newKind, "the new key in "+keys.newPath); err != nil {
		return err
	}
	subject := "the key the sync repo is encrypted to now, in " + keys.oldPath + ","
	return checkIdentityDecrypts(c.encryption, subject, func() (string, error) { return keys.oldRecipient, nil })
}

// newRecipients returns the recipient list the repo moves to, new key first:
// explicit when given, otherwise the configured list with the old key's
// recipient replaced. age refuses to encrypt one file to both post-quantum
// and classic keys, so a list that would mix them is refused, as is one that
// keeps the key being retired.
func (c *RekeyCommand) newRecipients(configured []string, keys *rekeyKeys, explicit []string) ([]string, error) {
	recipients := []string{keys.newRecipient}
	source := configured
	if len(explicit) > 0 {
		source = explicit
	}
	for _, recipient := range source {
		recipient = strings.TrimSpace(recipient)
		if recipient == "" || slices.Contains(recipients, recipient) {
			continue
		}
		if recipient == keys.oldRecipient {
			if len(explicit) > 0 {
				return nil, errors.New("--recipient names the key being retired, which would still open every file")
			}
			continue
		}
		recipients = append(recipients, recipient)
	}

	newKind := entities.RecipientKind(keys.newRecipient)
	var otherKind []string
	for _, recipient := range recipients[1:] {
		if entities.RecipientKind(recipient) != newKind {
			otherKind = append(otherKind, recipient)
		}
	}
	if len(otherKind) > 0 {
		return nil, fmt.Errorf("age cannot encrypt one file to both post-quantum and classic keys, and "+
			"the new key is %s while %d other recipient(s) are not; pass --recipient for every device's "+
			"new key, or remove the others from config.yaml first", newKind, len(otherKind))
	}
	if _, err := c.encryption.Encrypt([]byte(rekeyProbe), recipients); err != nil {
		return nil, fmt.Errorf("the new recipients cannot be encrypted to: %w", err)
	}
	return recipients, nil
}

// checkPendingChanges refuses a clone with uncommitted changes, unless each
// one is a change an interrupted re-key to the same key left behind: a file
// that opens with the new key, a bundle renamed away, or a config.yaml that
// already lists the new key's recipient instead of the old one's.
func (c *RekeyCommand) checkPendingChanges(
	root *os.Root,
	configRel string,
	config *entities.Config,
	dirs map[string]bool,
	keys *rekeyKeys,
) error {
	clean, err := c.gitRepo.IsClean()
	if err != nil {
		return fmt.Errorf("failed to check git status: %w", err)
	}
	if clean {
		return nil
	}
	changed, err := c.gitRepo.ChangedFiles()
	if err != nil {
		return fmt.Errorf("failed to list the uncommitted changes: %w", err)
	}

	var foreign []string
	for _, rel := range changed {
		if !c.isOwnChange(root, rel, configRel, config, dirs, keys) {
			foreign = append(foreign, rel)
		}
	}
	if len(foreign) > 0 {
		return fmt.Errorf("the sync repo has uncommitted changes a re-key did not make; commit and push "+
			"them, or discard them, first: %s", listPaths(foreign))
	}
	logger.Infof("finishing the re-key that left %d uncommitted change(s)", len(changed))
	return nil
}

// isOwnChange reports whether the uncommitted change at rel is one a re-key
// to keys makes.
func (c *RekeyCommand) isOwnChange(
	root *os.Root,
	rel, configRel string,
	config *entities.Config,
	dirs map[string]bool,
	keys *rekeyKeys,
) bool {
	if rel == configRel {
		recipients := config.Encryption.Recipients
		return slices.Contains(recipients, keys.newRecipient) && !slices.Contains(recipients, keys.oldRecipient)
	}
	if !strings.HasSuffix(rel, ageSuffix) {
		return false
	}
	content, err := root.ReadFile(filepath.FromSlash(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return dirs[path.Dir(rel)]
	}
	if err != nil {
		return false
	}
	_, err = c.encryption.Decrypt(content, keys.newPath)
	return err == nil
}

// planRepo finds every age file of the clone outside git's directory and
// aisync's device-local state, and works out what the re-key does with it.
// It fails, having changed nothing, when a file opens with neither key.
// Every path stays inside root, the clone, so a symlink swapped in during
// the walk cannot lead it elsewhere.
func (c *RekeyCommand) planRepo(root *os.Root, dirs map[string]bool, keys *rekeyKeys) (*rekeyPlan, error) {
	plan := &rekeyPlan{}
	err := fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if rel != "." && (entry.Name() == gitMetadataDir || rel == aisyncStateDir) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(rel, ageSuffix) {
			return nil
		}
		return c.planFile(plan, root, rel, entry, dirs[path.Dir(rel)], keys)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan the sync repo: %w", err)
	}
	if len(plan.unreadable) > 0 {
		return nil, fmt.Errorf("%d file(s) open with neither key, so nothing was changed: %s",
			len(plan.unreadable), listPaths(plan.unreadable))
	}
	return plan, nil
}

// planFile works out what the re-key does with one age file. A file in a
// bundle target that holds a bundle gets the name the new key gives it.
func (c *RekeyCommand) planFile(
	plan *rekeyPlan,
	root *os.Root,
	rel string,
	entry fs.DirEntry,
	inBundleTarget bool,
	keys *rekeyKeys,
) error {
	content, err := root.ReadFile(filepath.FromSlash(rel))
	if err != nil {
		return err
	}
	info, err := entry.Info()
	if err != nil {
		return err
	}
	file := rekeyFile{from: rel, to: rel, perm: info.Mode().Perm()}

	if inBundleTarget {
		isBundle, bundleErr := c.planBundle(plan, file, content, keys)
		if bundleErr != nil || isBundle {
			return bundleErr
		}
	}

	switch {
	case c.opens(content, keys.oldPath):
		plan.files = append(plan.files, file)
	case c.opens(content, keys.newPath):
		plan.alreadyNew++
	default:
		plan.unreadable = append(plan.unreadable, rel)
	}
	return nil
}

// planBundle plans a file of a bundle target that holds a bundle, under the
// name the new key gives it, and reports whether the file was one.
func (c *RekeyCommand) planBundle(plan *rekeyPlan, file rekeyFile, content []byte, keys *rekeyKeys) (bool, error) {
	manifest, openedWithOld := c.bundleManifest(content, keys)
	if manifest == nil {
		return false, nil
	}
	hash, err := c.bundles.HashName(manifest.OriginalName, keys.newPath)
	if err != nil {
		return false, fmt.Errorf("failed to name the bundle %s for the new key: %w", file.from, err)
	}
	file.to = path.Join(path.Dir(file.from), hash+ageSuffix)
	switch {
	case openedWithOld:
		plan.files = append(plan.files, file)
	case file.to != file.from:
		file.renameOnly = true
		plan.files = append(plan.files, file)
	default:
		plan.alreadyNew++
	}
	return true, nil
}

// bundleManifest returns the manifest of a bundle and whether the old key
// opened it, or nil when content is no bundle either key opens.
func (c *RekeyCommand) bundleManifest(content []byte, keys *rekeyKeys) (*entities.BundleManifest, bool) {
	if manifest, _, err := c.bundles.Extract(content, keys.oldPath); err == nil {
		return manifest, true
	}
	if manifest, _, err := c.bundles.Extract(content, keys.newPath); err == nil {
		return manifest, false
	}
	return nil, false
}

// opens reports whether the identity at identityPath decrypts content.
func (c *RekeyCommand) opens(content []byte, identityPath string) bool {
	_, err := c.encryption.Decrypt(content, identityPath)
	return err == nil
}

// rewriteRepo re-encrypts and renames the planned files and saves the new
// recipients to config.yaml. Files are staged in aisync's device-local state
// directory, which git ignores, so a run that dies midway leaves no stray
// file in the working tree; the next run clears what is left there.
func (c *RekeyCommand) rewriteRepo(
	configPath string,
	root *os.Root,
	config *entities.Config,
	plan *rekeyPlan,
	keys *rekeyKeys,
	recipients []string,
) error {
	if err := root.MkdirAll(aisyncStateDir, privateExecutableMode); err != nil {
		return fmt.Errorf("failed to create %s in the sync repo: %w", aisyncStateDir, err)
	}
	removeStaged(root, aisyncStateDir, rekeyStagingPrefix)
	for _, file := range plan.files {
		if err := c.rewriteFile(root, file, keys, recipients); err != nil {
			return fmt.Errorf("failed to re-encrypt %s (run the re-key again to finish): %w", file.from, err)
		}
	}
	if slices.Equal(config.Encryption.Recipients, recipients) {
		return nil
	}
	config.Encryption.Recipients = recipients
	if err := c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to save the new recipients (run the re-key again to finish): %w", err)
	}
	return nil
}

// rewriteFile re-encrypts one planned file of root, the clone, to recipients,
// under its new name when it has one. The new file is complete before the
// old name goes away.
func (c *RekeyCommand) rewriteFile(root *os.Root, file rekeyFile, keys *rekeyKeys, recipients []string) error {
	from := filepath.FromSlash(file.from)
	to := filepath.FromSlash(file.to)
	if file.renameOnly {
		if _, err := root.Lstat(to); err == nil {
			logger.Warnf("leaving %s as it is: %s already exists", file.from, file.to)
			return nil
		}
		return root.Rename(from, to)
	}

	content, err := root.ReadFile(from)
	if err != nil {
		return err
	}
	plaintext, err := c.encryption.Decrypt(content, keys.oldPath)
	if err != nil {
		return err
	}
	ciphertext, err := c.encryption.Encrypt(plaintext, recipients)
	if err != nil {
		return err
	}
	if err = writeFileReplacing(root, to, ciphertext, file.perm); err != nil {
		return err
	}
	if to != from {
		return root.Remove(from)
	}
	return nil
}

// commitAndPush commits the re-encrypted files, marked as a change to how they
// are stored only, so history lookups keep each file's last real change, and
// pushes. The push runs even with nothing new to commit, so a commit whose
// push failed before is pushed now.
func (c *RekeyCommand) commitAndPush(hasRemote bool) (bool, error) {
	clean, err := c.gitRepo.IsClean()
	if err != nil {
		return false, fmt.Errorf("failed to check git status: %w", err)
	}
	if !clean {
		hostname, _ := os.Hostname()
		message := fmt.Sprintf("sync(%s): re-encrypted the sync repo to a new age key\n\n%s: %s",
			hostname, entities.ChangeTrailerKey, entities.ChangeEncryptionOnly)
		if err = c.gitRepo.CommitAll(message); err != nil {
			return false, fmt.Errorf("failed to commit the re-encrypted files (run the re-key again "+
				"to finish): %w", err)
		}
	}
	if !hasRemote {
		return false, nil
	}
	pushed, err := c.gitRepo.Push()
	if err != nil {
		return false, fmt.Errorf("committed the re-encrypted files locally but could not push them "+
			"(run the re-key again to retry): %w", err)
	}
	return pushed, nil
}

// rekeyConversations moves the transcript branch to the new recipients,
// fetching again when another device published meanwhile.
func (c *RekeyCommand) rekeyConversations(
	config *entities.Config,
	repoPath string,
	hasRemote bool,
	keys *rekeyKeys,
	recipients []string,
) (int, error) {
	if c.transcripts == nil || !hasRemote || !syncsConversations(config) {
		return 0, nil
	}
	branch := config.Sync.EffectiveTranscriptsBranch()
	hostname, _ := os.Hostname()
	message := fmt.Sprintf("sync(%s): re-encrypted the conversations to a new age key", hostname)
	for attempt := 1; ; attempt++ {
		count, err := c.transcripts.Rekey(repoPath, branch, keys.oldPath, keys.newPath, recipients, message)
		if err == nil {
			return count, nil
		}
		if !errors.Is(err, repositories.ErrSnapshotMoved) || attempt == transcriptPublishAttempts {
			return 0, fmt.Errorf("re-encrypted the sync branch, but not the conversations on the %s branch "+
				"(run the re-key again to finish): %w", branch, err)
		}
	}
}

// countConversations counts the conversations a re-key would re-encrypt.
func (c *RekeyCommand) countConversations(
	config *entities.Config,
	repoPath string,
	hasRemote bool,
	keys *rekeyKeys,
) (int, error) {
	if c.transcripts == nil || !hasRemote || !syncsConversations(config) {
		return 0, nil
	}
	branch := config.Sync.EffectiveTranscriptsBranch()
	snapshot, err := c.transcripts.Fetch(repoPath, branch, keys.oldPath)
	if err == nil {
		return len(snapshot.Files), nil
	}
	if _, newErr := c.transcripts.Fetch(repoPath, branch, keys.newPath); newErr == nil {
		return 0, nil
	}
	return 0, fmt.Errorf("failed to read the conversations on the %s branch: %w", branch, err)
}

// switchIdentity puts the new identity where this device reads its key,
// keeping the identity there before as "<file>.old-<UTC time>", and returns
// the kept file's path. The new file is written and checked beside the
// target before anything is moved, and every step stays inside the
// identity's directory.
func (c *RekeyCommand) switchIdentity(keys *rekeyKeys) (string, error) {
	current, err := c.encryption.ExportPublicKey(keys.identityPath)
	if err == nil && current == keys.newRecipient {
		return "", nil
	}
	content, err := os.ReadFile(keys.newPath)
	if err != nil {
		return "", fmt.Errorf("failed to read the new identity: %w", err)
	}
	dir, base := filepath.Dir(keys.identityPath), filepath.Base(keys.identityPath)
	if err = os.MkdirAll(dir, privateExecutableMode); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("failed to open %s: %w", dir, err)
	}
	defer root.Close()

	prefix := "." + base + rekeyStagingPrefix
	removeStaged(root, ".", prefix)
	staged, err := writeStagedFile(root, ".", prefix, content, privateFileMode)
	if err != nil {
		return "", fmt.Errorf("failed to stage the new identity in %s: %w", dir, err)
	}
	stagedRecipient, err := c.encryption.ExportPublicKey(filepath.Join(dir, staged))
	if err != nil || stagedRecipient != keys.newRecipient {
		_ = root.Remove(staged)
		return "", fmt.Errorf("the staged copy of the new identity, %s, does not hold the new key",
			filepath.Join(dir, staged))
	}

	kept := ""
	if _, err = root.Lstat(base); err == nil {
		kept = c.keptIdentityName(root, base)
		if err = root.Rename(base, kept); err != nil {
			_ = root.Remove(staged)
			return "", fmt.Errorf("failed to keep the previous identity: %w", err)
		}
	}
	if err = root.Rename(staged, base); err != nil {
		if kept != "" {
			_ = root.Rename(kept, base)
		}
		_ = root.Remove(staged)
		return "", fmt.Errorf("failed to install the new identity: %w", err)
	}
	if kept == "" {
		return "", nil
	}
	return filepath.Join(dir, kept), nil
}

// keptIdentityName names the file of root a replaced identity named base is
// kept in, "<base>.old-<UTC time>", with a number after it when that name is
// taken.
func (c *RekeyCommand) keptIdentityName(root *os.Root, base string) string {
	name := base + ".old-" + c.now().UTC().Format(keptIdentityTimeFormat)
	kept := name
	for n := 1; ; n++ {
		if _, err := root.Lstat(kept); errors.Is(err, fs.ErrNotExist) {
			return kept
		}
		kept = fmt.Sprintf("%s.%d", name, n)
	}
}

// result summarises the plan as the result of a re-key.
func (p *rekeyPlan) result(keys *rekeyKeys, recipients []string) *RekeyResult {
	result := &RekeyResult{IdentityPath: keys.identityPath, Recipients: recipients, AlreadyNew: p.alreadyNew}
	for _, file := range p.files {
		if !file.renameOnly {
			result.Files++
		}
		if file.to != file.from {
			result.Bundles++
		}
	}
	return result
}

// identityFilePath expands the configured identity path, falling back to the
// AISYNC_KEY_FILE environment variable and then the default location.
func identityFilePath(identity string) string {
	if identity == "" {
		if envKey := os.Getenv("AISYNC_KEY_FILE"); envKey != "" {
			return ExpandHome(envKey)
		}
		identity = "~/.config/aisync/key.txt"
	}
	return ExpandHome(identity)
}

// bundleTargetDirs returns the slash-separated repo directories that hold
// bundles, "personal/<tool>/<target>", for every bundle spec of every tool,
// enabled or not, since a disabled tool's bundles are encrypted all the same.
func bundleTargetDirs(config *entities.Config) map[string]bool {
	dirs := make(map[string]bool)
	for toolName, tool := range config.Tools {
		for _, spec := range tool.Bundles {
			if spec.Target != "" {
				dirs[path.Join(namespacePersonal, toolName, filepath.ToSlash(spec.Target))] = true
			}
		}
	}
	return dirs
}

// syncsConversations reports whether any tool syncs its conversations.
func syncsConversations(config *entities.Config) bool {
	for _, tool := range config.Tools {
		if tool.Transcripts != nil {
			return true
		}
	}
	return false
}

// repoRelative returns name as a slash-separated path relative to repoPath,
// or "" when it lies outside the repo.
func repoRelative(repoPath, name string) string {
	rel, err := filepath.Rel(repoPath, name)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// listPaths joins paths for a message, sorted, naming at most maxListedPaths.
func listPaths(paths []string) string {
	sorted := slices.Sorted(slices.Values(paths))
	if len(sorted) <= maxListedPaths {
		return strings.Join(sorted, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(sorted[:maxListedPaths], ", "), len(sorted)-maxListedPaths)
}

// removeStaged removes what a re-key that died midway left in dir of root:
// regular files whose names start with prefix, which never reached their
// place.
func removeStaged(root *os.Root, dir, prefix string) {
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		leftover := filepath.Join(dir, entry.Name())
		if root.Remove(leftover) == nil {
			logger.Infof("removed %s, left by an earlier re-key", leftover)
		}
	}
}

// writeFileReplacing writes data to name in root, the clone, through a file
// staged in aisync's device-local state directory and renamed over it, so
// name never holds a partial write.
func writeFileReplacing(root *os.Root, name string, data []byte, perm fs.FileMode) error {
	staged, err := writeStagedFile(root, aisyncStateDir, rekeyStagingPrefix, data, perm)
	if err != nil {
		return err
	}
	if err = root.Rename(staged, name); err != nil {
		_ = root.Remove(staged)
		return err
	}
	return nil
}

// writeStagedFile writes data to a new file in dir of root, named prefix
// followed by random characters, and returns its name in root. The
// permission bits of perm are set through the open file (fchmod): a chmod by
// path through [os.Root.Chmod] calls fchmodat2, which Android's seccomp
// policy kills the process for.
func writeStagedFile(root *os.Root, dir, prefix string, data []byte, perm fs.FileMode) (string, error) {
	name := filepath.Join(dir, prefix+rand.Text())
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFileMode)
	if err != nil {
		return "", err
	}
	if err = writeAndClose(file, data, perm); err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return name, nil
}

// writeAndClose sets the permission bits of file, writes data, flushes it to
// disk and closes the file, which it always does.
func writeAndClose(file *os.File, data []byte, perm fs.FileMode) error {
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
