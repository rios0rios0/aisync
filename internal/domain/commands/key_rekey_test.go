package commands_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/commands"
	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
	"github.com/rios0rios0/aisync/test/doubles"
)

const (
	rekeyOldRecipient   = "age1oldkey"
	rekeyNewRecipient   = "age1pq1newkey"
	rekeyStranger       = "age1stranger"
	rekeyRulePath       = "personal/claude/rules/style.md.age"
	rekeyScriptPath     = "personal/claude/scripts/run.sh.age"
	rekeyForbiddenPath  = ".aisync-forbidden.age"
	rekeyBundleDir      = "personal/claude/projects"
	rekeyBundleOriginal = "alpha"
)

// rekeyNow is the time the re-key in these tests runs at.
func rekeyNow() time.Time {
	return time.Date(2026, 12, 15, 10, 15, 0, 0, time.UTC)
}

// rekeyFixture is a sync repo encrypted to the old key, with the identities
// a re-key moves between and the doubles a RekeyCommand needs.
type rekeyFixture struct {
	t           *testing.T
	repo        string
	configPath  string
	identity    string
	oldKey      string
	newKey      string
	config      *entities.Config
	configRepo  *doubles.MockConfigRepository
	git         *doubles.WorkTreeGitRepository
	age         *doubles.FakeAgeService
	bundles     *doubles.FakeBundleService
	transcripts *doubles.MockTranscriptService
	// plaintexts holds what each age file of the repo decrypts to.
	plaintexts map[string][]byte
}

// newRekeyFixture builds a sync repo whose files are encrypted to
// rekeyOldRecipient, configured with recipients, and a new identity that
// answers to newRecipient. The repo's state is its last commit.
func newRekeyFixture(t *testing.T, newRecipient string, recipients []string) *rekeyFixture {
	t.Helper()
	root := t.TempDir()
	age := &doubles.FakeAgeService{}
	f := &rekeyFixture{
		t:           t,
		repo:        filepath.Join(root, "repo"),
		identity:    filepath.Join(root, "home", "key.txt"),
		oldKey:      filepath.Join(root, "keys", "old.txt"),
		newKey:      filepath.Join(root, "keys", "new.txt"),
		age:         age,
		bundles:     &doubles.FakeBundleService{Encryption: age},
		transcripts: &doubles.MockTranscriptService{Files: map[string]entities.TranscriptFile{"a": {}, "b": {}}},
		plaintexts:  make(map[string][]byte),
	}
	f.configPath = filepath.Join(f.repo, "config.yaml")
	writeRekeyFile(t, f.oldKey, doubles.FakeIdentity(rekeyOldRecipient), 0o600)
	writeRekeyFile(t, f.newKey, doubles.FakeIdentity(newRecipient), 0o600)
	writeRekeyFile(t, f.identity, doubles.FakeIdentity(rekeyOldRecipient), 0o600)

	f.writeEncrypted(rekeyRulePath, []byte("always write tests"), 0o600, rekeyOldRecipient)
	f.writeEncrypted(rekeyScriptPath, []byte("#!/bin/sh\necho hello\n"), 0o700, rekeyOldRecipient)
	f.writeEncrypted(rekeyForbiddenPath, []byte("codename\n"), 0o600, rekeyOldRecipient)
	f.writeEncrypted(f.bundlePath(f.oldKey), doubles.FakeBundlePlaintext(rekeyBundleOriginal), 0o600,
		rekeyOldRecipient)
	writeRekeyFile(t, filepath.Join(f.repo, "README.md"), []byte("not encrypted"), 0o600)
	gitFile := f.encrypt([]byte("git"), rekeyStranger)
	writeRekeyFile(t, filepath.Join(f.repo, ".git", "objects", "pack.age"), gitFile, 0o600)
	stateFile := f.encrypt([]byte("state"), rekeyStranger)
	writeRekeyFile(t, filepath.Join(f.repo, ".aisync", "cache.age"), stateFile, 0o600)

	f.config = &entities.Config{
		Encryption: entities.EncryptionConfig{Identity: f.identity, Recipients: recipients},
		Tools: map[string]entities.Tool{"claude": {
			Path:        filepath.Join(root, "claude-home"),
			Enabled:     true,
			Bundles:     []entities.BundleSpec{{Source: "projects", Target: "projects"}},
			Transcripts: &entities.TranscriptSpec{Dir: "projects", Logs: []string{"*/*.jsonl"}},
		}},
	}
	f.configRepo = &doubles.MockConfigRepository{Config: f.config}
	git, err := doubles.NewWorkTreeGitRepository(f.repo)
	require.NoError(t, err)
	git.HasRemoteVal = true
	f.git = git
	return f
}

func writeRekeyFile(t *testing.T, path string, content []byte, perm os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, content, perm))
	require.NoError(t, os.Chmod(path, perm))
}

func (f *rekeyFixture) encrypt(plaintext []byte, recipients ...string) []byte {
	f.t.Helper()
	ciphertext, err := f.age.Encrypt(plaintext, recipients)
	require.NoError(f.t, err)
	return ciphertext
}

func (f *rekeyFixture) writeEncrypted(rel string, plaintext []byte, perm os.FileMode, recipients ...string) {
	f.t.Helper()
	writeRekeyFile(f.t, filepath.Join(f.repo, filepath.FromSlash(rel)), f.encrypt(plaintext, recipients...), perm)
	f.plaintexts[rel] = plaintext
}

// bundlePath is where the bundle of rekeyBundleOriginal is stored for the key
// at identityPath.
func (f *rekeyFixture) bundlePath(identityPath string) string {
	f.t.Helper()
	hash, err := f.bundles.HashName(rekeyBundleOriginal, identityPath)
	require.NoError(f.t, err)
	return rekeyBundleDir + "/" + hash + ".age"
}

func (f *rekeyFixture) command() *commands.RekeyCommand {
	cmd := commands.NewRekeyCommand(f.configRepo, f.git, f.age, f.bundles, f.transcripts)
	commands.SetRekeyClock(cmd, rekeyNow)
	return cmd
}

func (f *rekeyFixture) run(opts commands.RekeyOptions) (*commands.RekeyResult, error) {
	if opts.NewIdentityPath == "" {
		opts.NewIdentityPath = f.newKey
	}
	return f.command().Execute(f.configPath, f.repo, opts)
}

func (f *rekeyFixture) read(rel string) []byte {
	f.t.Helper()
	content, err := os.ReadFile(filepath.Join(f.repo, filepath.FromSlash(rel)))
	require.NoError(f.t, err)
	return content
}

// opens reports whether the identity at identityPath decrypts rel to the
// plaintext it held before the re-key.
func (f *rekeyFixture) opens(rel, plaintextOf, identityPath string) bool {
	f.t.Helper()
	plaintext, err := f.age.Decrypt(f.read(rel), identityPath)
	return err == nil && string(plaintext) == string(f.plaintexts[plaintextOf])
}

func (f *rekeyFixture) identityRecipient() string {
	f.t.Helper()
	recipient, err := f.age.ExportPublicKey(f.identity)
	require.NoError(f.t, err)
	return recipient
}

func TestRekeyCommand_Execute(t *testing.T) {
	t.Parallel()

	t.Run("should re-encrypt every file to the new key when the repo is on the old key", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		oldBundle := f.bundlePath(f.oldKey)
		newBundle := f.bundlePath(f.newKey)

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		for _, rel := range []string{rekeyRulePath, rekeyScriptPath, rekeyForbiddenPath} {
			assert.True(t, f.opens(rel, rel, f.newKey), "%s should open with the new key", rel)
			assert.False(t, f.opens(rel, rel, f.oldKey), "%s should no longer open with the old key", rel)
		}
		assert.True(t, f.opens(newBundle, oldBundle, f.newKey))
		assert.NoFileExists(t, filepath.Join(f.repo, filepath.FromSlash(oldBundle)))
		info, err := os.Stat(filepath.Join(f.repo, rekeyScriptPath))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
		assert.Equal(t, 4, result.Files)
		assert.Equal(t, 1, result.Bundles)
		assert.Equal(t, 0, result.AlreadyNew)
		assert.Equal(t, []string{rekeyNewRecipient}, result.Recipients)
		assert.Equal(t, []string{rekeyNewRecipient}, f.configRepo.SavedConfig.Encryption.Recipients)
	})

	t.Run("should commit as an encryption-only change and push when it re-encrypted files", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, f.git.PullCalls)
		assert.Equal(t, 1, f.git.CommitAllCalls)
		assert.Contains(t, f.git.CommitMsg, entities.ChangeTrailerKey+": "+entities.ChangeEncryptionOnly)
		assert.Equal(t, 1, f.git.PushCalls)
		assert.True(t, result.Pushed)
		clean, err := f.git.IsClean()
		require.NoError(t, err)
		assert.True(t, clean)
	})

	t.Run("should switch this device to the new key and keep the old one when it is done", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		kept := f.identity + ".old-20261215T101500Z"

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, rekeyNewRecipient, f.identityRecipient())
		assert.Equal(t, kept, result.KeptIdentity)
		keptContent, err := os.ReadFile(kept)
		require.NoError(t, err)
		assert.Equal(t, doubles.FakeIdentity(rekeyOldRecipient), keptContent)
		info, err := os.Stat(f.identity)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(f.identity), ".*rekey*"))
		require.NoError(t, err)
		assert.Empty(t, leftovers)
	})

	t.Run("should number the kept identity when its stamped name is taken", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		stamped := f.identity + ".old-20261215T101500Z"
		writeRekeyFile(t, stamped, []byte("an earlier key"), 0o600)

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, stamped+".1", result.KeptIdentity)
		earlier, err := os.ReadFile(stamped)
		require.NoError(t, err)
		assert.Equal(t, "an earlier key", string(earlier))
	})

	t.Run("should re-encrypt the conversations to the new recipients when a tool syncs them", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, f.transcripts.RekeyCalls)
		assert.Equal(t, f.identity, f.transcripts.RekeyOldIdentity)
		assert.Equal(t, f.newKey, f.transcripts.RekeyNewIdentity)
		assert.Equal(t, []string{rekeyNewRecipient}, f.transcripts.RekeyRecipients)
		assert.Equal(t, 2, result.Conversations)
	})

	t.Run("should publish the conversations again when another device published meanwhile", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		f.transcripts.RekeyErrs = []error{repositories.ErrSnapshotMoved}

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, 2, f.transcripts.RekeyCalls)
		assert.Equal(t, 2, result.Conversations)
	})

	t.Run("should keep the old identity when the conversations cannot be re-encrypted", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		f.transcripts.RekeyErrs = []error{errors.New("remote unreachable")}

		// when
		_, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "run the re-key again")
		assert.Equal(t, 1, f.git.PushCalls)
		assert.Equal(t, rekeyOldRecipient, f.identityRecipient())
	})

	t.Run("should leave the conversations alone when no tool syncs them", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		tool := f.config.Tools["claude"]
		tool.Transcripts = nil
		f.config.Tools["claude"] = tool

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, 0, f.transcripts.RekeyCalls)
		assert.Equal(t, 0, result.Conversations)
	})

	t.Run("should leave git's directory and aisync's device-local state alone when scanning", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		gitFile := f.read(".git/objects/pack.age")
		stateFile := f.read(".aisync/cache.age")

		// when
		_, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, gitFile, f.read(".git/objects/pack.age"))
		assert.Equal(t, stateFile, f.read(".aisync/cache.age"))
	})

	t.Run("should refuse and change nothing when a file opens with neither key", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		f.writeEncrypted("personal/claude/rules/foreign.md.age", []byte("foreign"), 0o600, rekeyStranger)
		var err error
		f.git, err = doubles.NewWorkTreeGitRepository(f.repo)
		require.NoError(t, err)
		f.git.HasRemoteVal = true
		before := f.read(rekeyRulePath)

		// when
		_, err = f.run(commands.RekeyOptions{})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "personal/claude/rules/foreign.md.age")
		assert.Equal(t, before, f.read(rekeyRulePath))
		assert.Equal(t, 0, f.configRepo.SaveCalls)
		assert.Equal(t, 0, f.git.CommitAllCalls)
		assert.Equal(t, rekeyOldRecipient, f.identityRecipient())
	})

	t.Run("should refuse when the repo has uncommitted changes a re-key did not make", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		writeRekeyFile(t, filepath.Join(f.repo, "README.md"), []byte("edited by hand"), 0o600)
		before := f.read(rekeyRulePath)

		// when
		_, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "README.md")
		assert.Equal(t, 0, f.git.PullCalls)
		assert.Equal(t, before, f.read(rekeyRulePath))
		assert.Equal(t, rekeyOldRecipient, f.identityRecipient())
	})

	t.Run("should refuse when the repo cannot be brought up to date with its remote", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		f.git.PullErr = errors.New("diverged")
		before := f.read(rekeyRulePath)

		// when
		_, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "up to date")
		assert.Equal(t, before, f.read(rekeyRulePath))
		assert.Equal(t, 0, f.git.CommitAllCalls)
	})

	t.Run("should finish the re-key when it is run again after failing midway", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		oldBundle := f.bundlePath(f.oldKey)
		newBundle := f.bundlePath(f.newKey)
		f.age.EncryptCalls = 0
		f.age.EncryptErrAfter = 3
		_, firstErr := f.run(commands.RekeyOptions{})
		f.age.EncryptErrAfter = 0

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, firstErr)
		assert.Contains(t, firstErr.Error(), "run the re-key again")
		require.NoError(t, err)
		for _, rel := range []string{rekeyRulePath, rekeyScriptPath, rekeyForbiddenPath} {
			assert.True(t, f.opens(rel, rel, f.newKey), "%s should open with the new key", rel)
		}
		assert.True(t, f.opens(newBundle, oldBundle, f.newKey))
		assert.Equal(t, 2, result.AlreadyNew)
		assert.Equal(t, 1, f.git.CommitAllCalls)
		assert.Equal(t, rekeyNewRecipient, f.identityRecipient())
		leftovers, err := filepath.Glob(filepath.Join(f.repo, ".aisync", ".rekey-*"))
		require.NoError(t, err)
		assert.Empty(t, leftovers)
	})

	t.Run("should push the earlier commit and switch keys when run again after a failed push", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		f.git.PushErr = errors.New("network down")
		_, firstErr := f.run(commands.RekeyOptions{})
		identityAfterFailure := f.identityRecipient()
		f.git.PushErr = nil

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, firstErr)
		assert.Equal(t, rekeyOldRecipient, identityAfterFailure)
		require.NoError(t, err)
		assert.Equal(t, 0, result.Files)
		assert.Equal(t, 4, result.AlreadyNew)
		assert.Equal(t, 1, f.git.CommitAllCalls)
		assert.Equal(t, 2, f.git.PushCalls)
		assert.True(t, result.Pushed)
		assert.Equal(t, rekeyNewRecipient, f.identityRecipient())
	})

	t.Run("should do nothing when the identity already is the new key", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyNewRecipient})
		writeRekeyFile(t, f.identity, doubles.FakeIdentity(rekeyNewRecipient), 0o600)

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.True(t, result.UpToDate)
		assert.Equal(t, 0, f.git.OpenCalls)
		assert.Equal(t, 0, f.git.PullCalls)
		assert.Equal(t, 0, f.configRepo.SaveCalls)
	})

	t.Run("should report what it would change and change nothing when it is a dry run", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		before := f.read(rekeyRulePath)

		// when
		result, err := f.run(commands.RekeyOptions{DryRun: true})

		// then
		require.NoError(t, err)
		assert.Equal(t, 4, result.Files)
		assert.Equal(t, 1, result.Bundles)
		assert.Equal(t, 2, result.Conversations)
		assert.Equal(t, before, f.read(rekeyRulePath))
		assert.Equal(t, 0, f.configRepo.SaveCalls)
		assert.Equal(t, 0, f.git.CommitAllCalls)
		assert.Equal(t, 0, f.git.PushCalls)
		assert.Equal(t, 0, f.transcripts.RekeyCalls)
		assert.Equal(t, rekeyOldRecipient, f.identityRecipient())
	})

	t.Run("should fail without changing anything when the new identity cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})

		// when
		_, err := f.run(commands.RekeyOptions{NewIdentityPath: filepath.Join(t.TempDir(), "missing.txt")})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "new identity")
		assert.Equal(t, 0, f.git.OpenCalls)
	})
}

func TestRekeyCommand_Recipients(t *testing.T) {
	t.Parallel()

	t.Run("should replace the old key's recipient and keep the others when none are given", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, "age1newclassic", []string{rekeyOldRecipient, "age1phone"})

		// when
		result, err := f.run(commands.RekeyOptions{})

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"age1newclassic", "age1phone"}, result.Recipients)
		recipients, err := doubles.FakeRecipientsOf(f.read(rekeyRulePath))
		require.NoError(t, err)
		assert.Equal(t, []string{"age1newclassic", "age1phone"}, recipients)
	})

	t.Run("should encrypt to the recipients given instead of the configured ones", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient, "age1phone"})

		// when
		result, err := f.run(commands.RekeyOptions{Recipients: []string{"age1pq1phone", rekeyNewRecipient}})

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{rekeyNewRecipient, "age1pq1phone"}, result.Recipients)
		assert.Equal(t, []string{rekeyNewRecipient, "age1pq1phone"}, f.configRepo.SavedConfig.Encryption.Recipients)
	})

	t.Run("should refuse and change nothing when the recipients would mix post-quantum and classic keys",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient, "age1phone"})
			before := f.read(rekeyRulePath)

			// when
			_, err := f.run(commands.RekeyOptions{})

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), "post-quantum and classic")
			assert.Equal(t, before, f.read(rekeyRulePath))
			assert.Equal(t, 0, f.configRepo.SaveCalls)
		})

	t.Run("should refuse when the recipients given name the key being retired", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, "age1newclassic", []string{rekeyOldRecipient})

		// when
		_, err := f.run(commands.RekeyOptions{Recipients: []string{rekeyOldRecipient}})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "retired")
		assert.Equal(t, 0, f.configRepo.SaveCalls)
	})

	t.Run("should commit the new recipients left uncommitted by an earlier run when it is run again",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
			f.git.CommitErr = errors.New("index locked")
			_, firstErr := f.run(commands.RekeyOptions{})
			f.git.CommitErr = nil
			writeRekeyFile(t, f.configPath, []byte("recipients: [new]"), 0o600)

			// when
			_, err := f.run(commands.RekeyOptions{})

			// then
			require.Error(t, firstErr)
			require.NoError(t, err)
			assert.Equal(t, 2, f.git.CommitAllCalls)
			assert.True(t, strings.HasPrefix(f.git.CommitMsg, "sync("))
			assert.Equal(t, rekeyNewRecipient, f.identityRecipient())
		})

	t.Run("should refuse a config file changed by hand when it still lists the old key", func(t *testing.T) {
		t.Parallel()
		// given
		f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
		writeRekeyFile(t, f.configPath, []byte("edited by hand"), 0o600)

		// when
		_, err := f.run(commands.RekeyOptions{})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "config.yaml")
		assert.Equal(t, 0, f.configRepo.SaveCalls)
	})
}

func TestRekeyCommand_PostQuantumPolicy(t *testing.T) {
	t.Parallel()

	t.Run("should move a classic repo to a post-quantum key when the policy is ALLOW_ONLY_DECRYPT",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
			f.age.Policy = entities.PostQuantumAllowOnlyDecrypt

			// when
			_, err := f.run(commands.RekeyOptions{})

			// then
			require.NoError(t, err)
			assert.True(t, f.opens(rekeyRulePath, rekeyRulePath, f.newKey))
			assert.Equal(t, []string{rekeyNewRecipient}, f.configRepo.SavedConfig.Encryption.Recipients)
			assert.Equal(t, rekeyNewRecipient, f.identityRecipient())
		})

	t.Run("should refuse before touching the clone when the old key is classic and the policy is YES",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newRekeyFixture(t, rekeyNewRecipient, []string{rekeyOldRecipient})
			f.age.Policy = entities.PostQuantumRequired
			before := f.read(rekeyRulePath)
			encrypted := f.age.EncryptCalls

			// when
			_, err := f.run(commands.RekeyOptions{})

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), "the key the sync repo is encrypted to now")
			assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT")
			assert.Equal(t, before, f.read(rekeyRulePath))
			assert.Equal(t, 0, f.configRepo.SaveCalls)
			assert.Equal(t, encrypted, f.age.EncryptCalls)
			assert.Equal(t, rekeyOldRecipient, f.identityRecipient())
		})

	t.Run("should refuse a classic new key before touching the clone when the policy refuses to encrypt to one",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newRekeyFixture(t, "age1classicnew", []string{rekeyOldRecipient})
			f.age.Policy = entities.PostQuantumAllowOnlyDecrypt
			before := f.read(rekeyRulePath)
			encrypted := f.age.EncryptCalls

			// when
			_, err := f.run(commands.RekeyOptions{})

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), "the new key in "+f.newKey+" is a classic X25519 key")
			assert.Equal(t, before, f.read(rekeyRulePath))
			assert.Equal(t, 0, f.configRepo.SaveCalls)
			assert.Equal(t, encrypted, f.age.EncryptCalls)
		})
}
