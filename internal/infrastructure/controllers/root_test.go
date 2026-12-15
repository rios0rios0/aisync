package controllers_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/infrastructure/controllers"
	"github.com/rios0rios0/aisync/internal/infrastructure/services"
)

func TestConfigWantsSystemGit(t *testing.T) {
	t.Parallel()

	t.Run("should be true when the config sets sync.use_system_git", func(t *testing.T) {
		t.Parallel()
		// given
		repoPath := t.TempDir()
		require.NoError(t, os.WriteFile(
			filepath.Join(repoPath, "config.yaml"),
			[]byte("sync:\n  branch: main\n  use_system_git: true\n"),
			0o600,
		))
		root, _ := controllers.NewRootCommand("test")
		require.NoError(t, root.ParseFlags([]string{"--repo", repoPath}))

		// when
		wants := controllers.ConfigWantsSystemGit(root)

		// then
		assert.True(t, wants)
	})

	t.Run("should be false when the config does not set it", func(t *testing.T) {
		t.Parallel()
		// given
		repoPath := t.TempDir()
		require.NoError(
			t,
			os.WriteFile(filepath.Join(repoPath, "config.yaml"), []byte("sync:\n  branch: main\n"), 0o600),
		)
		root, _ := controllers.NewRootCommand("test")
		require.NoError(t, root.ParseFlags([]string{"--repo", repoPath}))

		// when
		wants := controllers.ConfigWantsSystemGit(root)

		// then
		assert.False(t, wants)
	})

	t.Run("should be false when there is no config yet", func(t *testing.T) {
		t.Parallel()
		// given
		root, _ := controllers.NewRootCommand("test")
		require.NoError(t, root.ParseFlags([]string{"--repo", t.TempDir()}))

		// when
		wants := controllers.ConfigWantsSystemGit(root)

		// then
		assert.False(t, wants)
	})
}

// TestDefaultExcludePath is not parallel: every sub-test sets AISYNC_EXCLUDE_FILE, and one
// sets HOME, with t.Setenv.
func TestDefaultExcludePath(t *testing.T) {
	t.Run("should name the file AISYNC_EXCLUDE_FILE points at", func(t *testing.T) {
		// given
		path := filepath.Join(t.TempDir(), "phone-excludes")
		t.Setenv("AISYNC_EXCLUDE_FILE", path)

		// when
		got := controllers.DefaultExcludePath()

		// then
		assert.Equal(t, path, got)
	})

	t.Run("should default to exclude beside the repo and key in aisync's config directory", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the config directory is under %APPDATA% on Windows")
		}
		// given
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("AISYNC_EXCLUDE_FILE", "")

		// when
		got := controllers.DefaultExcludePath()

		// then
		assert.Equal(t, filepath.Join(home, ".config", "aisync", "exclude"), got)
		assert.Equal(t, filepath.Dir(controllers.DefaultRepoPath()), filepath.Dir(got))
	})
}

func TestKeyRekeyCommand(t *testing.T) {
	t.Parallel()

	t.Run("should offer rekey in the key group with its flags", func(t *testing.T) {
		t.Parallel()
		// given
		root, _ := controllers.NewRootCommand("test")

		// when
		rekey, _, err := root.Find([]string{"key", "rekey"})

		// then
		require.NoError(t, err)
		require.Equal(t, "rekey", rekey.Name())
		for _, name := range []string{"new-key", "old-key", "recipient", "dry-run"} {
			assert.NotNil(t, rekey.Flags().Lookup(name), "flag --%s", name)
		}
		assert.Equal(t, []string{"true"},
			rekey.Flags().Lookup("new-key").Annotations[cobra.BashCompOneRequiredFlag])
	})

	t.Run("should refuse to run when no new key is named", func(t *testing.T) {
		t.Parallel()
		// given
		root, _ := controllers.NewRootCommand("test")
		root.SetArgs([]string{"key", "rekey", "--repo", t.TempDir()})
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})

		// when
		err := root.Execute()

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "new-key")
	})

	t.Run("should report nothing to do when the new key is the one the sync repo uses", func(t *testing.T) {
		t.Parallel()
		// given
		repoPath := t.TempDir()
		identity := filepath.Join(t.TempDir(), "key.txt")
		recipient, err := services.NewAgeEncryptionService().GenerateKey(identity)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(
			filepath.Join(repoPath, "config.yaml"),
			[]byte("encryption:\n  identity: "+identity+"\n  recipients:\n    - "+recipient+"\n"),
			0o600,
		))
		root, _ := controllers.NewRootCommand("test")
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"key", "rekey", "--repo", repoPath, "--new-key", identity})

		// when
		err = root.Execute()

		// then
		require.NoError(t, err)
		assert.Contains(t, out.String(), "nothing to do")
	})
}
