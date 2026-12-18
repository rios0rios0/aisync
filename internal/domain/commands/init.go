package commands

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
)

// defaultGitignore is the starter content written to .gitignore by
// `aisync init`. It excludes per-device runtime state under .aisync/ that
// must never travel between devices: state.json (ETag cache for external
// sources, registered-device list) and journal.json (pending atomic-apply
// operations from in-progress pulls). The .gitkeep negation preserves the
// .aisync/ directory itself so its presence is tracked even when empty.
const defaultGitignore = `# aisync default ignore — per-device runtime state.
# .aisync/ holds files that are local to each device (ETag cache, atomic-apply
# journal) and must NOT be committed. The .gitkeep negation keeps the empty
# directory tracked so a fresh clone still has the expected layout.
.aisync/*
!.aisync/.gitkeep
`

// defaultAisyncIgnore is the starter content written to .aisyncignore by
// `aisync init`. These are basename and simple-glob patterns for files that
// users almost never want to sync across devices. Structural exclusion
// works inversely: the compiled-in per-tool allowlist in
// entities/allowlist.go syncs only paths whose tool-relative form matches
// an explicit entry, so unknown vendor directories are dropped by default
// rather than silently leaking through a deny-list. The allowlist cannot
// be overridden, whereas this file can.
const defaultAisyncIgnore = `# aisync default ignore — user-overridable basename patterns.
# Structural exclusion works the other way around: aisync's compiled-in
# per-tool allowlist (entities/allowlist.go) syncs only paths that match
# an explicit entry, so unknown vendor directories are dropped by default
# and the allowlist ships updated with every aisync release.

# editor / OS junk
*.tmp
*.swp
*.bak
*.old
*.orig
*.log
*.backup
*.backup.*
.DS_Store
Thumbs.db

# AI-assistant planning documents.
# Plans are generated from conversation context and frequently contain
# internal repo paths, customer/project names, and other NDA-sensitive
# strings. Comment out the lines below if you want to sync them anyway.
plans/

# Tool-managed .gitignore files (e.g. ~/.cursor/.gitignore) typically
# start with "*" to ignore everything in the tool dir and only un-ignore
# allowlisted subpaths. When such a .gitignore is synced into
# personal/<tool>/, it silently hides any sibling files git would
# otherwise track — including files aisync just encrypted
# (mcp.json.age, settings.local.json.age). Excluding tool-level
# .gitignore files forces the repo root .gitignore to be the single
# source of truth for git-ignore semantics inside the aifiles repo.
**/.gitignore
`

// defaultAisyncEncrypt is the starter content written to .aisyncencrypt by
// `aisync init`. Patterns match repo-relative paths under personal/<tool>/
// (same form used by .gitattributes). Anything matched here is age-encrypted
// before commit. The default set is deliberately over-cautious: we'd rather
// encrypt an innocuous file than silently commit a credential in plaintext.
// Users can tighten or remove patterns by editing this file.
const defaultAisyncEncrypt = `# aisync default encrypt patterns.
# Matched against repo-relative paths under personal/<tool>/. Anything matched
# is age-encrypted before being committed. The list is deliberately broad —
# it is safer to encrypt an innocuous file than to miss a credential.
# Remove or tighten patterns here as needed; the compiled deny-list still
# blocks outright-dangerous files regardless of this list.

# ---------- user memories (all supported AI tools) ----------
personal/**/memories/**

# ---------- local / device-specific settings ----------
personal/**/settings.local.json
personal/**/*.local.json
personal/**/local.settings.json

# ---------- MCP / agent-server configs (often carry API tokens) ----------
personal/**/mcp.json
personal/**/mcp.local.json

# ---------- environment files ----------
personal/**/.env
personal/**/.env.*
personal/**/.envrc

# ---------- private keys (any format) ----------
personal/**/*.key
personal/**/*.pem
personal/**/*.p12
personal/**/*.pfx
personal/**/*.jks
personal/**/*.keystore
personal/**/*.asc
personal/**/*.gpg
personal/**/secring.*
personal/**/id_rsa
personal/**/id_dsa
personal/**/id_ecdsa
personal/**/id_ed25519
personal/**/keys/**
personal/**/private_keys/**

# ---------- generic credentials / tokens ----------
personal/**/credentials
personal/**/credentials.*
personal/**/*.credentials
personal/**/*.token
personal/**/*.secret
personal/**/*.private
personal/**/secrets/**
personal/**/auth.json
personal/**/.netrc
personal/**/.pypirc
personal/**/.npmrc
personal/**/.dockerconfigjson

# ---------- session / cookie state ----------
personal/**/*.session
personal/**/*.cookies
personal/**/sessions/**
`

// InitCommand creates or clones an aifiles repository.
type InitCommand struct {
	configRepo        repositories.ConfigRepository
	stateRepo         repositories.StateRepository
	toolDetector      repositories.ToolDetector
	gitRepo           repositories.GitRepository
	encryptionService repositories.EncryptionService
	opSecretRepo      repositories.OpSecretRepository
	sshAliasRepo      repositories.SSHAliasRepository
}

// NewInitCommand creates a new InitCommand.
func NewInitCommand(
	configRepo repositories.ConfigRepository,
	stateRepo repositories.StateRepository,
	toolDetector repositories.ToolDetector,
	gitRepo repositories.GitRepository,
	encryptionService repositories.EncryptionService,
	opSecretRepo repositories.OpSecretRepository,
	sshAliasRepo repositories.SSHAliasRepository,
) *InitCommand {
	return &InitCommand{
		configRepo:        configRepo,
		stateRepo:         stateRepo,
		toolDetector:      toolDetector,
		gitRepo:           gitRepo,
		encryptionService: encryptionService,
		opSecretRepo:      opSecretRepo,
		sshAliasRepo:      sshAliasRepo,
	}
}

// Execute initializes a new aifiles repo at the given path. If a GitHub username
// is provided, it clones <user>/aifiles from GitHub. If a remoteURL is provided,
// it clones from that URL. Otherwise it creates a fresh local repo. The keyPath
// parameter allows importing an existing age identity during clone. kind is the
// kind of age key a fresh repo makes when this device has none; a clone makes
// no key, since it is encrypted to the recipients its config.yaml lists, so it
// refuses [entities.ClassicKey].
func (c *InitCommand) Execute(repoPath, githubUser, remoteURL, keyPath string, kind entities.KeyKind) error {
	cloneURL := c.resolveCloneURL(githubUser, remoteURL)

	if cloneURL != "" {
		if kind == entities.ClassicKey {
			return errors.New("--classic applies only to a new sync repo: a clone makes no key, " +
				"and is encrypted to the recipients its config.yaml lists")
		}
		return c.executeClone(repoPath, cloneURL, keyPath)
	}

	return c.executeCreate(repoPath, kind)
}

// resolveCloneURL determines the Git clone URL from the provided arguments.
// A --remote flag takes priority over a positional GitHub username.
func (c *InitCommand) resolveCloneURL(githubUser, remoteURL string) string {
	if remoteURL != "" {
		return remoteURL
	}
	if githubUser != "" {
		return fmt.Sprintf("git@github.com:%s/aifiles.git", githubUser)
	}
	return ""
}

// executeClone clones an existing aifiles repository and ensures the local state
// is initialised for this device. If keyPath is provided, the age identity is
// imported from that path into the configured identity location. Falls back to
// the AISYNC_KEY_FILE environment variable when keyPath is empty. When neither
// source is available and the cloned config has encryption.op.enabled = true,
// the age identity is imported automatically from 1Password.
func (c *InitCommand) executeClone(repoPath, cloneURL, keyPath string) error {
	keyPath = c.resolveKeyPath(keyPath)

	if keyPath != "" {
		subject := "the key in " + keyPath
		recipientOf := func() (string, error) { return c.encryptionService.ExportPublicKey(keyPath) }
		if err := checkIdentityDecrypts(c.encryptionService, subject, recipientOf); err != nil {
			return err
		}
	}

	logger.Infof("cloning aifiles repo from %s into %s", cloneURL, repoPath)

	if err := os.MkdirAll(filepath.Dir(repoPath), 0700); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}

	if err := c.cloneWithSSHFallback(cloneURL, repoPath); err != nil {
		return err
	}

	if keyPath != "" {
		if err := c.importAgeKey(repoPath, keyPath); err != nil {
			return err
		}
	} else {
		if importErr := c.importFromOpIfConfigured(repoPath); importErr != nil {
			logger.Warnf("1Password key import failed: %v — run `aisync key import-from-op` manually", importErr)
		}
	}

	c.detectAndUpdateTools(repoPath)
	if err := c.ensureStateExists(repoPath); err != nil {
		return err
	}

	// Upgrade legacy cloned repos that predate default ignore/encrypt files.
	// Never overwrite user-customised content; just fill in missing files.
	if err := c.writeDefaultGitignoreIfMissing(repoPath); err != nil {
		logger.Warnf("failed to write default .gitignore: %v", err)
	}
	if err := c.writeDefaultIgnoreIfMissing(repoPath); err != nil {
		logger.Warnf("failed to write default .aisyncignore: %v", err)
	}
	if err := c.writeDefaultEncryptIfMissing(repoPath); err != nil {
		logger.Warnf("failed to write default .aisyncencrypt: %v", err)
	}

	logger.Info("aifiles repo cloned successfully")
	fmt.Fprintf(os.Stdout, "\nSync repo cloned to %s\n\n", repoPath)
	fmt.Fprintln(os.Stdout, "Next steps:")
	fmt.Fprintln(os.Stdout, "  aisync pull")
	fmt.Fprintln(os.Stdout)

	return nil
}

// cloneWithSSHFallback tries to clone cloneURL directly. If the clone fails
// and the URL is SSH-format, it reads ~/.ssh/config via sshAliasRepo and
// retries with each matching Host alias (e.g. "github.com-mine"). Failures
// to read ~/.ssh/config are logged but do not propagate, so the original
// clone error remains the user-visible failure.
func (c *InitCommand) cloneWithSSHFallback(cloneURL, repoPath string) error {
	err := c.gitRepo.Clone(cloneURL, repoPath, "main")
	if err == nil {
		return nil
	}

	if c.sshAliasRepo == nil {
		return fmt.Errorf("failed to clone repository: %w", err)
	}

	hostname := extractSSHHostname(cloneURL)
	if hostname == "" {
		return fmt.Errorf("failed to clone repository: %w", err)
	}

	aliases, aliasErr := c.sshAliasRepo.ResolveAliases(hostname)
	if aliasErr != nil {
		logger.Warnf("could not read SSH config for alias fallback: %v", aliasErr)
	}
	for _, alias := range aliases {
		aliasURL := rewriteSSHHost(cloneURL, alias)
		if aliasURL == "" {
			continue
		}
		// go-git's PlainClone leaves a partial .git/ skeleton behind on
		// failure. Without removing repoPath the retry would fail with
		// "repository already exists" before the alias auth was ever
		// tested, defeating the whole fallback. Best-effort: ignore
		// RemoveAll errors so a failure here still produces a meaningful
		// "could not clone" error rather than masking it with cleanup
		// noise.
		_ = os.RemoveAll(repoPath)
		logger.Infof("direct clone failed — retrying with SSH alias %q", alias)
		if cloneErr := c.gitRepo.Clone(aliasURL, repoPath, "main"); cloneErr == nil {
			return nil
		}
	}

	if len(aliases) > 0 {
		return fmt.Errorf(
			"failed to clone repository from %s (also tried %d SSH aliases): %w",
			cloneURL,
			len(aliases),
			err,
		)
	}
	return fmt.Errorf("failed to clone repository: %w", err)
}

// importFromOpIfConfigured checks whether the cloned config has
// encryption.op.enabled = true and, if so, imports the age identity from
// 1Password using opSecretRepo. No-ops silently when op is not configured,
// opSecretRepo is nil, or an identity file already exists at the configured
// path — re-running `aisync init` against an existing setup must not
// clobber a working key.
func (c *InitCommand) importFromOpIfConfigured(repoPath string) error {
	if c.opSecretRepo == nil {
		return nil
	}

	configPath := filepath.Join(repoPath, "config.yaml")
	config, loadErr := c.configRepo.Load(configPath)
	if loadErr != nil {
		if errors.Is(loadErr, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to load config %s: %w", configPath, loadErr)
	}

	if config.Encryption.Op == nil || !config.Encryption.Op.Enabled {
		return nil
	}

	identityPath := ExpandHome(config.Encryption.Identity)
	if _, statErr := os.Stat(identityPath); statErr == nil {
		logger.Infof("age identity already present at %s — skipping 1Password import", identityPath)
		return nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("failed to stat identity file %s: %w", identityPath, statErr)
	}

	vault := config.Encryption.Op.Vault
	item := config.Encryption.Op.ItemOrDefault()

	content, err := c.opSecretRepo.GetIdentity(vault, item)
	if err != nil {
		return fmt.Errorf("1Password lookup failed for item %q: %w", item, err)
	}

	subject := fmt.Sprintf("the key in 1Password item %q", item)
	recipientOf := func() (string, error) { return c.encryptionService.ExportPublicKeyContent([]byte(content)) }
	if checkErr := checkIdentityDecrypts(c.encryptionService, subject, recipientOf); checkErr != nil {
		return checkErr
	}

	if mkErr := os.MkdirAll(filepath.Dir(identityPath), 0700); mkErr != nil {
		return fmt.Errorf("failed to create identity directory: %w", mkErr)
	}
	if importErr := c.encryptionService.ImportKeyContent([]byte(content), identityPath); importErr != nil {
		return fmt.Errorf("failed to import age identity from 1Password: %w", importErr)
	}

	logger.Infof("imported age identity from 1Password to %s", identityPath)
	fmt.Fprintln(os.Stdout, "Age identity imported from 1Password.")
	return nil
}

// extractSSHHostname returns the hostname portion of an SSH git URL.
// Handles scp-style "<user>@<host>:<path>" (any user, not just "git") and
// "ssh://<user>@<host>/<path>" formats. Returns empty string for non-SSH
// URLs (e.g. HTTPS).
func extractSSHHostname(cloneURL string) string {
	if strings.HasPrefix(cloneURL, "ssh://") {
		rest := cloneURL[len("ssh://"):]
		if i := strings.Index(rest, "@"); i >= 0 {
			rest = rest[i+1:]
		}
		if before, _, ok := strings.Cut(rest, "/"); ok {
			return before
		}
		return rest
	}
	if user, host, ok := splitSCPStyle(cloneURL); ok && user != "" {
		return host
	}
	return ""
}

// rewriteSSHHost replaces the hostname in an SSH git URL with alias.
// Preserves the original user portion for scp-style URLs so the rewrite
// works for any "<user>@<host>:<path>" form, not only "git@...".
// Returns empty string when the URL format is not recognised.
func rewriteSSHHost(cloneURL, alias string) string {
	if strings.HasPrefix(cloneURL, "ssh://") {
		rest := cloneURL[len("ssh://"):]
		userAt := ""
		if i := strings.Index(rest, "@"); i >= 0 {
			userAt = rest[:i+1]
			rest = rest[i+1:]
		}
		if i := strings.Index(rest, "/"); i >= 0 {
			return "ssh://" + userAt + alias + rest[i:]
		}
		return "ssh://" + userAt + alias
	}
	if user, _, ok := splitSCPStyle(cloneURL); ok && user != "" {
		colon := strings.Index(cloneURL, ":")
		return user + "@" + alias + cloneURL[colon:]
	}
	return ""
}

// splitSCPStyle parses a scp-style git URL of the form "<user>@<host>:<path>"
// (e.g. "git@github.com:owner/repo.git"). The "@" must precede the ":" — URLs
// with a colon before the "@" are treated as not scp-style. Returns ok=false
// for any other input (HTTPS URLs, plain paths, etc.).
func splitSCPStyle(raw string) (string, string, bool) {
	at := strings.Index(raw, "@")
	colon := strings.Index(raw, ":")
	if at <= 0 || colon <= at+1 {
		return "", "", false
	}
	return raw[:at], raw[at+1 : colon], true
}

// resolveKeyPath falls back to the AISYNC_KEY_FILE env var when no explicit key
// path is given.
func (c *InitCommand) resolveKeyPath(keyPath string) string {
	if keyPath == "" {
		if envKey := os.Getenv("AISYNC_KEY_FILE"); envKey != "" {
			logger.Infof("using key file from AISYNC_KEY_FILE environment variable: %s", envKey)
			return envKey
		}
	}
	return keyPath
}

// importAgeKey loads the config to determine the identity destination and imports
// the age key from keyPath.
func (c *InitCommand) importAgeKey(repoPath, keyPath string) error {
	configPath := filepath.Join(repoPath, "config.yaml")
	config, loadErr := c.configRepo.Load(configPath)
	if loadErr != nil {
		logger.Warnf("failed to load config for key import: %v", loadErr)
		return nil
	}

	destPath := ExpandHome(config.Encryption.Identity)
	if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return fmt.Errorf("failed to create identity directory: %w", err)
	}
	if err := c.encryptionService.ImportKey(keyPath, destPath); err != nil {
		return fmt.Errorf("failed to import age identity: %w", err)
	}
	logger.Infof("imported age identity from %s to %s", keyPath, destPath)
	return nil
}

// detectAndUpdateTools detects installed AI tools and merges them into the config.
func (c *InitCommand) detectAndUpdateTools(repoPath string) {
	configPath := filepath.Join(repoPath, "config.yaml")
	config, loadErr := c.configRepo.Load(configPath)
	if loadErr != nil {
		return
	}

	detected := c.toolDetector.DetectInstalled(entities.DefaultTools())
	if config.Tools == nil {
		config.Tools = make(map[string]entities.Tool)
	}
	for name, tool := range detected {
		if _, exists := config.Tools[name]; !exists {
			config.Tools[name] = tool
		}
	}
	if saveErr := c.configRepo.Save(configPath, config); saveErr != nil {
		logger.Warnf("failed to update config with detected tools: %v", saveErr)
	}
}

// ensureStateExists creates the state file for this device if it does not exist.
func (c *InitCommand) ensureStateExists(repoPath string) error {
	if c.stateRepo.Exists(repoPath) {
		return nil
	}

	hostname, _ := os.Hostname()
	state := entities.NewState(hostname)
	if err := c.stateRepo.Save(repoPath, state); err != nil {
		return fmt.Errorf("failed to write state: %w", err)
	}
	return nil
}

// executeCreate scaffolds a brand-new aifiles repository with default config,
// directory structure, and an initialised Git repo. When this device has no age
// identity yet, it makes one of the given kind.
func (c *InitCommand) executeCreate(repoPath string, kind entities.KeyKind) error {
	configPath := filepath.Join(repoPath, "config.yaml")
	if c.configRepo.Exists(configPath) {
		return fmt.Errorf("aifiles repo already exists at %s", repoPath)
	}

	logger.Infof("initializing aifiles repo at %s", repoPath)

	if err := c.scaffoldDirectories(repoPath); err != nil {
		return err
	}

	if err := c.writeDefaultGitignoreIfMissing(repoPath); err != nil {
		return fmt.Errorf("failed to write default .gitignore: %w", err)
	}
	if err := c.writeDefaultIgnoreIfMissing(repoPath); err != nil {
		return fmt.Errorf("failed to write default .aisyncignore: %w", err)
	}
	if err := c.writeDefaultEncryptIfMissing(repoPath); err != nil {
		return fmt.Errorf("failed to write default .aisyncencrypt: %w", err)
	}

	config := c.buildDefaultConfig()

	// Populate the age identity and recipient list in memory BEFORE writing
	// config.yaml. Writing the recipient list and the config file in a single
	// Save eliminates the interrupt window where the repo could otherwise
	// land with `recipients: []` on disk and silently push plaintext secrets
	// on the next `aisync push`.
	if err := c.ensureAgeKeyAndRecipient(config, kind); err != nil {
		return err
	}

	if err := c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	hostname, _ := os.Hostname()
	state := entities.NewState(hostname)
	if err := c.stateRepo.Save(repoPath, state); err != nil {
		return fmt.Errorf("failed to write state: %w", err)
	}

	if err := c.initGitRepo(repoPath); err != nil {
		return err
	}

	c.promptRemoteSetup()

	logger.Info("aifiles repo initialized successfully")
	fmt.Fprintf(os.Stdout, "\nSync repo initialized at %s\n\n", repoPath)
	fmt.Fprintln(os.Stdout, "Next steps:")
	fmt.Fprintln(os.Stdout, "  aisync source add <name> --repo <owner/repo> --branch <branch>")
	fmt.Fprintln(os.Stdout, "  aisync pull")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Browse curated sources at https://github.com/rios0rios0/guide")

	return nil
}

// writeDefaultGitignoreIfMissing writes the default .gitignore content to the
// repo root if no .gitignore file exists there. Existing files are left
// untouched so user customisations survive re-runs of init. Without this,
// per-device .aisync/state.json and .aisync/journal.json end up staged on
// every device.
func (c *InitCommand) writeDefaultGitignoreIfMissing(repoPath string) error {
	return writeFileIfMissing(filepath.Join(repoPath, ".gitignore"), []byte(defaultGitignore))
}

// writeDefaultIgnoreIfMissing writes the default .aisyncignore content to the
// repo root if no .aisyncignore file exists there. Existing files are left
// untouched so user customisations survive re-runs of init.
func (c *InitCommand) writeDefaultIgnoreIfMissing(repoPath string) error {
	return writeFileIfMissing(filepath.Join(repoPath, ".aisyncignore"), []byte(defaultAisyncIgnore))
}

// writeDefaultEncryptIfMissing writes the default .aisyncencrypt content to
// the repo root if no .aisyncencrypt file exists there. Existing files are
// left untouched so user customisations survive re-runs of init.
func (c *InitCommand) writeDefaultEncryptIfMissing(repoPath string) error {
	return writeFileIfMissing(filepath.Join(repoPath, ".aisyncencrypt"), []byte(defaultAisyncEncrypt))
}

// writeFileIfMissing writes content to path only if path does not already
// exist. If the file exists, nothing is changed and nil is returned.
func writeFileIfMissing(path string, content []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to stat %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", path, err)
	}
	return os.WriteFile(path, content, 0600)
}

// writeFileForce writes content to path unconditionally, overwriting any
// existing file. The parent directory is created if missing.
func writeFileForce(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", path, err)
	}
	return os.WriteFile(path, content, 0600)
}

// RefreshScaffolding overwrites the scaffolding files (.gitignore,
// .aisyncignore, .aisyncencrypt) with the latest default templates
// shipped with this aisync release. Used to upgrade older aifiles repos
// whose scaffolding pre-dates recent template changes — for example,
// repos initialised before the comprehensive `.aisyncencrypt` pattern
// list (which catches mcp.json, .env, private keys, credentials) was
// added, or before the `**/.gitignore` exclusion was added to
// `.aisyncignore`. config.yaml, repo content, and Git state are left
// untouched.
//
// Local edits to these scaffolding files ARE overwritten — users with
// custom additions should save them externally and reapply after the
// refresh.
func (c *InitCommand) RefreshScaffolding(repoPath string) error {
	configPath := filepath.Join(repoPath, "config.yaml")
	if !c.configRepo.Exists(configPath) {
		return fmt.Errorf("no aifiles repo found at %s (run `aisync init` first)", repoPath)
	}

	files := []struct {
		path    string
		content string
	}{
		{filepath.Join(repoPath, ".gitignore"), defaultGitignore},
		{filepath.Join(repoPath, ".aisyncignore"), defaultAisyncIgnore},
		{filepath.Join(repoPath, ".aisyncencrypt"), defaultAisyncEncrypt},
	}

	for _, f := range files {
		if err := writeFileForce(f.path, []byte(f.content)); err != nil {
			return fmt.Errorf("failed to refresh %s: %w", f.path, err)
		}
		logger.WithField("file", filepath.Base(f.path)).Info("refreshed scaffolding file")
	}

	logger.Info("scaffolding files refreshed; review the changes with `git diff` before committing")
	fmt.Fprintf(os.Stdout, "\nScaffolding refreshed at %s\n", repoPath)
	fmt.Fprintln(os.Stdout, "Review changes: git diff -- .gitignore .aisyncignore .aisyncencrypt")
	fmt.Fprintln(os.Stdout)
	return nil
}

// scaffoldDirectories creates the minimal aifiles directory layout: the two
// namespace roots (personal/ and shared/) plus the .aisync/ device-state
// directory. Tool-specific subdirectories (e.g. personal/claude/rules/) are
// deliberately NOT pre-created — they emerge organically when push/pull
// calls [os.MkdirAll] for the tools that are actually installed on each
// device. This keeps fresh repos from being polluted with empty placeholder
// directories for AI tools the user does not use.
func (c *InitCommand) scaffoldDirectories(repoPath string) error {
	dirs := []string{
		namespacePersonal,
		namespaceShared,
		".aisync",
	}

	for _, dir := range dirs {
		fullPath := filepath.Join(repoPath, dir)
		if err := os.MkdirAll(fullPath, 0700); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", fullPath, err)
		}
		gitkeep := filepath.Join(fullPath, ".gitkeep")
		if err := os.WriteFile(gitkeep, []byte{}, 0600); err != nil {
			return fmt.Errorf("failed to create .gitkeep in %s: %w", fullPath, err)
		}
	}
	return nil
}

// buildDefaultConfig creates the default aifiles config with ONLY the tools
// that are actually installed on this device. Tools that are not detected
// are left out of the fresh config entirely (rather than included with
// `enabled: false`). This keeps the file small and focused on what the user
// actually uses. To enable an additional tool later, add it to config.yaml
// by hand or re-run `aisync init` on a machine where the tool is installed.
func (c *InitCommand) buildDefaultConfig() *entities.Config {
	detected := c.toolDetector.DetectInstalled(entities.DefaultTools())
	enabled := make(map[string]entities.Tool, len(detected))
	for name, tool := range detected {
		if tool.Enabled {
			enabled[name] = tool
		}
	}

	return &entities.Config{
		Sync: entities.SyncConfig{
			Remote:       "",
			Branch:       "main",
			AutoPush:     false,
			Debounce:     "60s",
			CommitPrefix: "sync",
		},
		Encryption: entities.EncryptionConfig{
			Identity:   "~/.config/aisync/key.txt",
			Recipients: []string{},
		},
		Tools:   enabled,
		Sources: []entities.Source{},
		Watch: entities.WatchConfig{
			PollingInterval: "30s",
			IgnoredPatterns: []string{"*.tmp", "*.swp"},
		},
	}
}

// ensureAgeKeyAndRecipient makes sure the fresh repo has a working age
// identity AND that its public key is registered as a recipient on the
// given config struct. It mutates config in memory only — callers are
// expected to persist the updated config themselves, which is how
// [InitCommand.executeCreate] keeps the config write atomic.
//
// There are two cases:
//
//  1. The identity file does not exist — generate a new keypair of the given
//     kind and set config.Encryption.Recipients to the new public key.
//  2. The identity file already exists (e.g. carried over from a previous
//     aisync install, imported from 1Password, or shared across repos) —
//     derive the public key via [repositories.EncryptionService.ExportPublicKey]
//     and append it to the recipient list if it is not already there, whatever
//     its kind.
//
// Before this change, case 2 silently left Recipients empty, which caused
// `aisync push` to skip encryption entirely and commit memories /
// settings.local.json as plaintext.
//
// In both cases a classic key is refused when the post-quantum policy refuses
// to encrypt to one, before anything is written.
func (c *InitCommand) ensureAgeKeyAndRecipient(config *entities.Config, kind entities.KeyKind) error {
	identityPath := ExpandHome(config.Encryption.Identity)

	if _, statErr := os.Stat(identityPath); os.IsNotExist(statErr) {
		return c.generateAndRegisterNewKey(identityPath, config, kind)
	} else if statErr != nil {
		return fmt.Errorf("failed to stat identity file %s: %w", identityPath, statErr)
	}

	return c.registerExistingKey(identityPath, config, kind)
}

// generateAndRegisterNewKey creates a fresh age keypair of the given kind at
// identityPath and sets the new public key as the sole recipient on the given
// config struct. It mutates config in memory only; the caller is expected to
// persist it.
func (c *InitCommand) generateAndRegisterNewKey(
	identityPath string,
	config *entities.Config,
	kind entities.KeyKind,
) error {
	if err := checkNewRecipient(c.encryptionService, config.Encryption.Recipients, kind, "the new key"); err != nil {
		return err
	}
	if kind == entities.ClassicKey {
		logger.Warn("making a classic X25519 key: a future quantum computer could decrypt what is encrypted to it")
	}

	if err := os.MkdirAll(filepath.Dir(identityPath), 0700); err != nil {
		return fmt.Errorf("failed to create identity directory: %w", err)
	}

	publicKey, genErr := c.encryptionService.GenerateKey(identityPath, kind)
	if genErr != nil {
		return fmt.Errorf("failed to generate age key: %w", genErr)
	}

	config.Encryption.Recipients = []string{publicKey}
	logger.Infof("generated %s age key pair at %s", kind, identityPath)
	return nil
}

// registerExistingKey derives the public key from an existing identity file
// and appends it to the recipient list on the given config struct if it is
// not already present. It mutates config in memory only; the caller is
// expected to persist it. The identity is kept whatever its kind: kind, the
// kind asked for, only names a key to make.
func (c *InitCommand) registerExistingKey(identityPath string, config *entities.Config, kind entities.KeyKind) error {
	publicKey, err := c.encryptionService.ExportPublicKey(identityPath)
	if err != nil {
		return fmt.Errorf("failed to derive public key from existing identity %s: %w", identityPath, err)
	}

	existingKind := entities.RecipientKind(publicKey)
	subject := "the existing key at " + identityPath
	if err = checkNewRecipient(c.encryptionService, config.Encryption.Recipients, existingKind, subject); err != nil {
		return fmt.Errorf("%w; or move it aside, and init makes a post-quantum key", err)
	}
	if existingKind != kind {
		logger.Warnf("reusing the %s key at %s rather than making a %s one: move it aside to make one", existingKind,
			identityPath, kind)
	}

	if slices.Contains(config.Encryption.Recipients, publicKey) {
		logger.Infof("reused existing age identity at %s (recipient already registered)", identityPath)
		return nil
	}

	config.Encryption.Recipients = append(config.Encryption.Recipients, publicKey)
	logger.Infof("reused existing age identity at %s and registered its public key as a recipient", identityPath)
	return nil
}

// initGitRepo initializes the Git repository, creates .gitattributes, and
// configures the clean/smudge encryption filter.
func (c *InitCommand) initGitRepo(repoPath string) error {
	gitattributesContent := "* text=auto eol=lf\npersonal/*/memories/** filter=aisync-crypt diff=aisync-crypt\npersonal/*/settings.local.json filter=aisync-crypt diff=aisync-crypt\n"
	gitattributesPath := filepath.Join(repoPath, ".gitattributes")
	if err := os.WriteFile(gitattributesPath, []byte(gitattributesContent), 0600); err != nil {
		return fmt.Errorf("failed to create .gitattributes: %w", err)
	}

	if err := c.gitRepo.Init(repoPath); err != nil {
		return fmt.Errorf("failed to initialize git repository: %w", err)
	}

	filterConfigs := map[string]string{
		"filter.aisync-crypt.clean":    "aisync _clean",
		"filter.aisync-crypt.smudge":   "aisync _smudge",
		"filter.aisync-crypt.required": "true",
	}
	for key, value := range filterConfigs {
		if err := c.gitRepo.SetConfig(key, value); err != nil {
			logger.Warnf("failed to set %s: %v", key, err)
		}
	}
	return nil
}

// promptRemoteSetup offers the user to configure a remote for cross-device sync.
func (c *InitCommand) promptRemoteSetup() {
	fmt.Fprintln(os.Stdout, "Tip: create a repo with \"gh repo create aifiles --private\" then paste the URL below")
	fmt.Fprint(os.Stdout, "Remote Git URL (leave empty to skip): ")
	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		if remoteURL := strings.TrimSpace(scanner.Text()); remoteURL != "" {
			if err := c.gitRepo.AddRemote("origin", remoteURL); err != nil {
				logger.Warnf("failed to add remote: %v", err)
			} else {
				logger.Infof("added remote 'origin' -> %s", remoteURL)
			}
		}
	}
}
