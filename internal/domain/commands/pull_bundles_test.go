package commands_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/commands"
	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
	"github.com/rios0rios0/aisync/test/doubles"
)

// newPullCommandWithBundles returns a PullCommand wired solely for the
// post-file-apply bundle step. Most fields stay nil because applyBundles
// only touches bundleService, bundleStateRepo, and promptService.
func newPullCommandWithBundles(
	bundleSvc repositories.BundleService,
	stateRepo repositories.BundleStateRepository,
	prompt repositories.PromptService,
) *commands.PullCommand {
	return commands.NewPullCommand(
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		prompt,
		bundleSvc, stateRepo,
	)
}

func TestPullCommand_PromptToRemoveBundleDeletedUpstream(t *testing.T) {
	t.Parallel()

	t.Run("should remove the local source dir when the user confirms", func(t *testing.T) {
		t.Parallel()

		// given — cache says we last saw bundle "stale-hash" mapped to
		// project "old-project"; the freshly-pulled bundle dir is empty
		// (the project was pruned upstream), and the local source dir
		// still exists. The prompt service is wired to confirm.
		toolPath := t.TempDir()
		repoPath := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(toolPath, "projects", "old-project"), 0o700))
		require.NoError(t, os.WriteFile(
			filepath.Join(toolPath, "projects", "old-project", "MEMORY.md"),
			[]byte("local notes"), 0o600,
		))
		require.NoError(t, os.MkdirAll(filepath.Join(repoPath, "personal", "claude", "projects"), 0o700))

		cached := entities.NewBundleState()
		cached.Bundles["stale-hash"] = entities.BundleStateEntry{
			OriginalName: "old-project",
			Tool:         "claude",
			Target:       "projects",
		}
		stateRepo := &doubles.MockBundleStateRepository{State: cached}
		bundleSvc := &doubles.MockBundleService{}
		prompt := &doubles.MockPromptService{Confirmation: true}

		cmd := newPullCommandWithBundles(bundleSvc, stateRepo, prompt)

		// Apply the bundle step through the exported test helper. This
		// config wires the claude projects bundle to the temporary repo so
		// the test exercises the deleted-upstream removal path.
		config := &entities.Config{
			Encryption: entities.EncryptionConfig{Identity: "/dev/null"},
			Tools: map[string]entities.Tool{
				"claude": {
					Path:    toolPath,
					Enabled: true,
					Bundles: []entities.BundleSpec{{Source: "projects", Target: "projects"}},
				},
			},
		}

		// when
		commands.ExposeApplyBundles(cmd, config, repoPath)

		// then
		assert.GreaterOrEqual(t, prompt.ConfirmationCalls, 1)
		_, err := os.Stat(filepath.Join(toolPath, "projects", "old-project"))
		assert.True(t, os.IsNotExist(err), "expected local project dir to be removed")
		require.NotNil(t, stateRepo.Saved)
		assert.Empty(t, stateRepo.Saved.Bundles, "saved state should reflect the empty current set")
	})

	t.Run("should keep the local source dir when the user declines", func(t *testing.T) {
		t.Parallel()

		// given
		toolPath := t.TempDir()
		repoPath := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(toolPath, "projects", "keep-me"), 0o700))
		require.NoError(t, os.WriteFile(
			filepath.Join(toolPath, "projects", "keep-me", "MEMORY.md"),
			[]byte("notes"), 0o600,
		))
		require.NoError(t, os.MkdirAll(filepath.Join(repoPath, "personal", "claude", "projects"), 0o700))

		cached := entities.NewBundleState()
		cached.Bundles["stale-hash"] = entities.BundleStateEntry{
			OriginalName: "keep-me",
			Tool:         "claude",
			Target:       "projects",
		}
		stateRepo := &doubles.MockBundleStateRepository{State: cached}
		bundleSvc := &doubles.MockBundleService{}
		prompt := &doubles.MockPromptService{Confirmation: false}

		cmd := newPullCommandWithBundles(bundleSvc, stateRepo, prompt)
		config := &entities.Config{
			Encryption: entities.EncryptionConfig{Identity: "/dev/null"},
			Tools: map[string]entities.Tool{
				"claude": {
					Path:    toolPath,
					Enabled: true,
					Bundles: []entities.BundleSpec{{Source: "projects", Target: "projects"}},
				},
			},
		}

		// when
		commands.ExposeApplyBundles(cmd, config, repoPath)

		// then
		assert.GreaterOrEqual(t, prompt.ConfirmationCalls, 1)
		_, err := os.Stat(filepath.Join(toolPath, "projects", "keep-me"))
		assert.NoError(t, err, "local project must survive declined deletion")
	})
}

// newRenamedBundleFixture lays out a pull in which the bundle of project
// "alpha", cached under its old name, arrives under a new one, as after a
// re-key, while the project's local directory exists.
func newRenamedBundleFixture(t *testing.T) (string, string, *entities.Config, *doubles.MockBundleStateRepository) {
	t.Helper()
	toolPath := t.TempDir()
	repoPath := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(toolPath, "projects", "alpha"), 0o700))
	targetDir := filepath.Join(repoPath, "personal", "claude", "projects")
	require.NoError(t, os.MkdirAll(targetDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "new-hash.age"), []byte("ciphertext"), 0o600))

	cached := entities.NewBundleState()
	cached.Bundles["claude/projects/old-hash"] = entities.BundleStateEntry{
		OriginalName: "alpha",
		Tool:         "claude",
		Target:       "projects",
	}
	config := &entities.Config{
		Encryption: entities.EncryptionConfig{Identity: "/dev/null"},
		Tools: map[string]entities.Tool{
			"claude": {
				Path:    toolPath,
				Enabled: true,
				Bundles: []entities.BundleSpec{{Source: "projects", Target: "projects"}},
			},
		},
	}
	return toolPath, repoPath, config, &doubles.MockBundleStateRepository{State: cached}
}

func TestPullCommand_BundlesUnderNewNames(t *testing.T) {
	t.Parallel()

	t.Run("should not offer to remove a bundle when the pull restored it under another name", func(t *testing.T) {
		t.Parallel()
		// given
		toolPath, repoPath, config, stateRepo := newRenamedBundleFixture(t)
		bundleSvc := &doubles.MockBundleService{
			ExtractManifest: &entities.BundleManifest{OriginalName: "alpha"},
			MergeReport:     &repositories.BundleMergeReport{},
		}
		prompt := &doubles.MockPromptService{Confirmation: true}
		cmd := newPullCommandWithBundles(bundleSvc, stateRepo, prompt)

		// when
		commands.ExposeApplyBundles(cmd, config, repoPath)

		// then
		assert.Equal(t, 0, prompt.ConfirmationCalls)
		assert.DirExists(t, filepath.Join(toolPath, "projects", "alpha"))
		require.NotNil(t, stateRepo.Saved)
		assert.Contains(t, stateRepo.Saved.Bundles, "claude/projects/new-hash")
		assert.NotContains(t, stateRepo.Saved.Bundles, "claude/projects/old-hash")
	})

	t.Run("should keep the cached bundles of a target when a bundle there could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		toolPath, repoPath, config, stateRepo := newRenamedBundleFixture(t)
		bundleSvc := &doubles.MockBundleService{ExtractErr: errors.New("no identity matched any of the recipients")}
		prompt := &doubles.MockPromptService{Confirmation: true}
		cmd := newPullCommandWithBundles(bundleSvc, stateRepo, prompt)

		// when
		commands.ExposeApplyBundles(cmd, config, repoPath)

		// then
		assert.Equal(t, 0, prompt.ConfirmationCalls)
		assert.DirExists(t, filepath.Join(toolPath, "projects", "alpha"))
		require.NotNil(t, stateRepo.Saved)
		assert.Contains(t, stateRepo.Saved.Bundles, "claude/projects/old-hash")
	})

	t.Run("should keep the cached bundles of a target when its merge fails", func(t *testing.T) {
		t.Parallel()
		// given
		toolPath, repoPath, config, stateRepo := newRenamedBundleFixture(t)
		bundleSvc := &doubles.MockBundleService{
			ExtractManifest: &entities.BundleManifest{OriginalName: "beta"},
			MergeErr:        errors.New("disk full"),
		}
		prompt := &doubles.MockPromptService{Confirmation: true}
		cmd := newPullCommandWithBundles(bundleSvc, stateRepo, prompt)

		// when
		commands.ExposeApplyBundles(cmd, config, repoPath)

		// then
		assert.Equal(t, 0, prompt.ConfirmationCalls)
		assert.DirExists(t, filepath.Join(toolPath, "projects", "alpha"))
		require.NotNil(t, stateRepo.Saved)
		assert.Contains(t, stateRepo.Saved.Bundles, "claude/projects/old-hash")
	})
}
