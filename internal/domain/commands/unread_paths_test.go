package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	logger "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/commands"
	"github.com/rios0rios0/aisync/internal/domain/entities"
)

// makeLink makes link a symlink to target, creating the folder it lies in.
func makeLink(t *testing.T, target, link string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.Symlink(target, link))
}

// warningRecorder keeps the warnings that name a path below dir. The tests
// share one logger and run in parallel, so any other warning is not theirs.
type warningRecorder struct {
	dir      string
	mu       sync.Mutex
	messages []string
}

func recordWarnings(dir string) *warningRecorder {
	recorder := &warningRecorder{dir: dir}
	logger.AddHook(recorder)
	return recorder
}

func (r *warningRecorder) Levels() []logger.Level { return []logger.Level{logger.WarnLevel} }

func (r *warningRecorder) Fire(entry *logger.Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Contains(entry.Message, r.dir) {
		r.messages = append(r.messages, entry.Message)
	}
	return nil
}

// withoutPermissions takes every permission off path until the test ends.
func withoutPermissions(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() <= 0 {
		t.Skip("permissions do not stop root, and Windows has no mode bits for them")
	}
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, info.Mode()) })
}

// unreadCases are the ways a file can be here although the scan does not read
// it. Each puts one at path, which has no folder yet.
func unreadCases() map[string]func(t *testing.T, path string) {
	return map[string]func(t *testing.T, path string){
		"a link leading outside": func(t *testing.T, path string) {
			t.Helper()
			target := filepath.Join(t.TempDir(), "elsewhere.md")
			writeFile(t, target, "kept elsewhere")
			makeLink(t, target, path)
		},
		"a relative link leading outside": func(t *testing.T, path string) {
			t.Helper()
			target := filepath.Join(t.TempDir(), "elsewhere.md")
			writeFile(t, target, "kept elsewhere")
			relative, err := filepath.Rel(filepath.Dir(path), target)
			require.NoError(t, err)
			makeLink(t, relative, path)
		},
		"a link whose target is gone": func(t *testing.T, path string) {
			t.Helper()
			makeLink(t, "gone.md", path)
		},
		"a file it may not read": func(t *testing.T, path string) {
			t.Helper()
			writeFile(t, path, "unreadable")
			withoutPermissions(t, path)
		},
		"a file in a folder it may not enter": func(t *testing.T, path string) {
			t.Helper()
			writeFile(t, path, "out of reach")
			withoutPermissions(t, filepath.Dir(path))
		},
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func TestPersonalSyncer_Sync_WithLinkedFolders(t *testing.T) {
	t.Parallel()

	both := commands.PersonalSyncOptions{Direction: entities.SyncBoth}

	t.Run("should leave both copies alone when the folder of a repo file is a link here", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		elsewhere := filepath.Join(t.TempDir(), "rules")
		writeFile(t, filepath.Join(elsewhere, "go.md"), "newer, behind the link")
		makeLink(t, elsewhere, filepath.Join(f.toolDir, "rules"))
		f.writeRepo("rules/go.md", "older, from the repo")
		f.writeRepo("agents/reviewer.md", "from the other machine")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		assert.Equal(t, "newer, behind the link", readFile(t, filepath.Join(elsewhere, "go.md")))
		repo, _ := f.readRepo("rules/go.md")
		assert.Equal(t, "older, from the repo", repo)
		_, recorded := f.savedBase("rules/go.md")
		assert.False(t, recorded, "a file left alone is not recorded as synced")
		assert.Equal(t, 1, report.Pulled, "only the file outside the linked folder arrives")
		assert.Equal(t, 0, f.prompt.ConflictCalls)
	})

	t.Run("should not delete the repo copy when the folder of a synced file became a link", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "go rules")
		f.writeRepo("rules/go.md", "go rules")
		makeLink(t, t.TempDir(), filepath.Join(f.toolDir, "rules"))

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readRepo("rules/go.md")
		assert.True(t, kept, "every other device still syncs it")
		assert.Equal(t, 0, report.DeletedRepo)
	})

	t.Run("should resume the merge when a real folder replaces the link", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "v1")
		f.writeRepo("rules/go.md", "v2 from the desktop")
		f.writeLocal("agents/reviewer.md", "reviewer")
		link := filepath.Join(f.toolDir, "rules")
		makeLink(t, t.TempDir(), link)
		_, err := f.sync(both)
		require.NoError(t, err)
		base, _ := f.savedBase("rules/go.md")
		require.Equal(t, checksumOf("v1"), base, "the manifest was rewritten for the agent and kept this base")
		require.NoError(t, os.Remove(link))
		f.writeLocal("rules/go.md", "v1")

		// when
		report, err := f.sync(both)

		// then only the repo side changed since the base, so it arrives without a conflict
		require.NoError(t, err)
		local, _ := f.readLocal("rules/go.md")
		assert.Equal(t, "v2 from the desktop", local)
		assert.Equal(t, 1, report.Pulled)
		assert.Equal(t, 0, f.prompt.ConflictCalls)
	})

	t.Run("should leave the link alone and sync its target when both are folders of one tool", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.writeLocal("rules/current/go.md", "newer, under the current name")
		makeLink(t, "current", filepath.Join(f.toolDir, "rules", "former"))
		f.writeRepo("rules/former/go.md", "older, under the former name")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		local, _ := f.readLocal("rules/current/go.md")
		assert.Equal(t, "newer, under the current name", local)
		current, _ := f.readRepo("rules/current/go.md")
		assert.Equal(t, "newer, under the current name", current)
		former, _ := f.readRepo("rules/former/go.md")
		assert.Equal(t, "older, under the former name", former)
		assert.Equal(t, 1, report.Pushed)
		assert.Equal(t, 0, report.Pulled)
	})

	t.Run("should still sync the rest when the target of a linked folder is gone", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		makeLink(t, filepath.Join(t.TempDir(), "gone"), filepath.Join(f.toolDir, "rules"))
		f.writeRepo("rules/go.md", "go rules")
		f.writeRepo("agents/reviewer.md", "from the other machine")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, pulled := f.readLocal("agents/reviewer.md")
		assert.True(t, pulled)
		assert.Equal(t, 1, report.Pulled)
	})

	t.Run("should warn once, naming the folder, when the repo holds files for a linked folder", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		link := filepath.Join(f.toolDir, "rules")
		makeLink(t, t.TempDir(), link)
		f.writeRepo("rules/go.md", "go rules")
		f.writeRepo("rules/java.md", "java rules")
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.sync(both)

		// then
		require.NoError(t, err)
		require.Len(t, warnings.messages, 1)
		assert.Contains(t, warnings.messages[0], link+": it is a linked folder")
	})

	t.Run("should not warn when this device excludes the linked folder", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		makeLink(t, t.TempDir(), filepath.Join(f.toolDir, "rules"))
		f.writeRepo("rules/go.md", "go rules")
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.syncExcluding(excluding("claude/rules/**"), both)

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings.messages)
	})

	t.Run("should sync as usual when the tool directory itself is a link", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		link := filepath.Join(t.TempDir(), "claude-home")
		makeLink(t, f.toolDir, link)
		f.config.Tools["claude"] = entities.Tool{Path: link, Enabled: true}
		f.writeLocal("rules/go.md", "go rules")
		f.writeRepo("agents/reviewer.md", "from the other machine")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, pushed := f.readRepo("rules/go.md")
		assert.True(t, pushed)
		_, pulled := f.readLocal("agents/reviewer.md")
		assert.True(t, pulled)
		assert.Equal(t, 1, report.Pushed)
		assert.Equal(t, 1, report.Pulled)
	})
}

func TestPersonalSyncer_Sync_WithUnreadFiles(t *testing.T) {
	t.Parallel()

	both := commands.PersonalSyncOptions{Direction: entities.SyncBoth}

	for name, put := range unreadCases() {
		t.Run("should not delete the repo copy when a synced file is now "+name, func(t *testing.T) {
			t.Parallel()
			// given
			f := newSyncFixture(t)
			f.base("rules/go.md", "v1")
			f.writeRepo("rules/go.md", "v1")
			f.writeLocal("agents/reviewer.md", "reviewer")
			put(t, filepath.Join(f.toolDir, "rules", "go.md"))

			// when
			report, err := f.sync(both)

			// then
			require.NoError(t, err)
			repo, _ := f.readRepo("rules/go.md")
			assert.Equal(t, "v1", repo, "every other device still syncs it")
			base, _ := f.savedBase("rules/go.md")
			assert.Equal(t, checksumOf("v1"), base, "the merge can resume where it stopped")
			assert.Equal(t, 0, report.DeletedRepo)
			assert.Equal(t, 1, report.Pushed, "the rest still syncs")
		})

		t.Run("should not replace the local file when a repo file is here as "+name, func(t *testing.T) {
			t.Parallel()
			// given
			f := newSyncFixture(t)
			f.writeRepo("rules/go.md", "from the repo")
			f.writeRepo("agents/reviewer.md", "from the other machine")
			put(t, filepath.Join(f.toolDir, "rules", "go.md"))

			// when
			report, err := f.sync(both)

			// then
			require.NoError(t, err)
			assert.NotContains(t, f.apply.StagedFiles, filepath.Join(f.toolDir, "rules", "go.md"))
			_, recorded := f.savedBase("rules/go.md")
			assert.False(t, recorded, "a file left alone is not recorded as synced")
			assert.Equal(t, 1, report.Pulled, "the rest still syncs")
			assert.Equal(t, 0, f.prompt.ConflictCalls)
		})
	}

	t.Run("should keep syncing a link that stays inside the tool directory", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.writeLocal("rules/go.md", "v2")
		makeLink(t, "go.md", filepath.Join(f.toolDir, "rules", "golang.md"))
		f.base("rules/golang.md", "v1")
		f.writeRepo("rules/golang.md", "v1")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		repo, _ := f.readRepo("rules/golang.md")
		assert.Equal(t, "v2", repo)
		assert.Equal(t, 2, report.Pushed)
	})

	t.Run("should warn, naming the file, when the repo holds a file that is a link here", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		link := filepath.Join(f.toolDir, "rules", "go.md")
		makeLink(t, filepath.Join(t.TempDir(), "elsewhere.md"), link)
		f.writeRepo("rules/go.md", "from the repo")
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.sync(both)

		// then
		require.NoError(t, err)
		require.Len(t, warnings.messages, 1)
		assert.Contains(t, warnings.messages[0], link+": it is a link")
	})

	t.Run("should not warn about a link when the repo holds no copy of it", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		makeLink(t, filepath.Join(t.TempDir(), "elsewhere.md"), filepath.Join(f.toolDir, "rules", "go.md"))
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.sync(both)

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings.messages)
	})

	t.Run("should warn once about a file it may not read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.writeRepo("rules/go.md", "from the repo")
		f.writeLocal("rules/go.md", "unreadable")
		withoutPermissions(t, filepath.Join(f.toolDir, "rules", "go.md"))
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.sync(both)

		// then
		require.NoError(t, err)
		assert.Len(t, warnings.messages, 1)
	})

	t.Run("should not delete any repo copy when the tool directory cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "v1")
		f.writeRepo("rules/go.md", "v1")
		f.writeLocal("rules/go.md", "v1")
		withoutPermissions(t, f.toolDir)

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readRepo("rules/go.md")
		assert.True(t, kept)
		assert.Equal(t, 0, report.DeletedRepo)
	})

	t.Run("should still delete the repo copy when a folder took the place of a synced file", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("skills/deploy", "v1")
		f.writeRepo("skills/deploy", "v1")
		f.writeLocal("skills/deploy/SKILL.md", "a folder now")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		skill, _ := f.readRepo("skills/deploy/SKILL.md")
		assert.Equal(t, "a folder now", skill)
		assert.Equal(t, 1, report.DeletedRepo)
	})

	t.Run("should still delete the repo copy when a file took the place of its folder", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("skills/deploy/SKILL.md", "v1")
		f.writeRepo("skills/deploy/SKILL.md", "v1")
		f.writeLocal("skills/deploy", "a file now")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readRepo("skills/deploy/SKILL.md")
		assert.False(t, kept)
		assert.Equal(t, 1, report.DeletedRepo)
	})

	t.Run("should not delete the local copy when the repo copy cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "v1")
		f.writeLocal("rules/go.md", "v1")
		f.writeRepo("rules/go.md", "v1")
		f.writeRepo("agents/reviewer.md", "from the other machine")
		withoutPermissions(t, filepath.Join(f.repoPath, "personal", "claude", "rules", "go.md"))

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readLocal("rules/go.md")
		assert.True(t, kept)
		base, _ := f.savedBase("rules/go.md")
		assert.Equal(t, checksumOf("v1"), base, "the merge can resume where it stopped")
		assert.Equal(t, 0, report.DeletedLocal)
		assert.Equal(t, 1, report.Pulled, "the rest still syncs")
	})

	t.Run("should not delete any local copy when a folder of the repo cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "v1")
		f.writeLocal("rules/go.md", "v1")
		f.writeRepo("rules/go.md", "v1")
		f.writeRepo("agents/reviewer.md", "from the other machine")
		withoutPermissions(t, filepath.Join(f.repoPath, "personal", "claude", "rules"))

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readLocal("rules/go.md")
		assert.True(t, kept)
		assert.Equal(t, 0, report.DeletedLocal)
		assert.Equal(t, 1, report.Pulled, "the rest still syncs")
	})

	t.Run("should not delete any local copy when the tool's folder in the repo cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		f.base("rules/go.md", "v1")
		f.writeLocal("rules/go.md", "v1")
		f.writeRepo("rules/go.md", "v1")
		withoutPermissions(t, filepath.Join(f.repoPath, "personal", "claude"))

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readLocal("rules/go.md")
		assert.True(t, kept)
		assert.Equal(t, 0, report.DeletedLocal)
	})

	t.Run("should leave both copies alone and warn when their folder in the repo is a link", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		elsewhere := filepath.Join(f.repoPath, "shared-rules")
		writeFile(t, filepath.Join(elsewhere, "go.md"), "behind the link")
		link := filepath.Join(f.repoPath, "personal", "claude", "rules")
		makeLink(t, elsewhere, link)
		f.base("rules/go.md", "v1")
		f.writeLocal("rules/go.md", "v1")
		f.writeLocal("rules/java.md", "new here")
		warnings := recordWarnings(f.repoPath)

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		_, kept := f.readLocal("rules/go.md")
		assert.True(t, kept)
		assert.Equal(t, "behind the link", readFile(t, filepath.Join(elsewhere, "go.md")))
		assert.Equal(t, 0, report.Pushed+report.DeletedLocal)
		assert.Len(t, warnings.messages, 1)
	})
}

func TestTranscriptSyncer_Sync_WithLinkedFolders(t *testing.T) {
	t.Parallel()

	both := commands.PersonalSyncOptions{Direction: entities.SyncBoth}
	recently := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	former := "claude/-former/memory/MEMORY.md"

	// renamed is a project folder that got a new name, whose former name kept
	// a link to the memories so older sessions still find them.
	renamed := func(t *testing.T) *transcriptFixture {
		t.Helper()
		f := newTranscriptFixture(t)
		f.writeConversation("-current/memory/MEMORY.md", "newer notes\n", recently)
		projects := filepath.Join(f.toolDir, "projects")
		makeLink(t, filepath.Join(projects, "-current", "memory"), filepath.Join(projects, "-former", "memory"))
		return f
	}

	t.Run("should not overwrite newer memories when the folder of a snapshot copy is a link here", func(t *testing.T) {
		t.Parallel()
		// given
		f := renamed(t)
		f.service.Seed(former, []byte("older notes\n"), recently, "laptop")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		current, _ := f.readConversation("-current/memory/MEMORY.md")
		assert.Equal(t, "newer notes\n", current)
		assert.Contains(t, f.service.Files, former, "the copy under the former name stays for the other devices")
		assert.NotContains(t, f.base.Base, former)
		assert.Equal(t, 1, report.Pushed, "the memories sync under their current name")
		assert.Equal(t, 0, report.Pulled)
	})

	t.Run("should not overwrite newer memories when the whole project folder is a link here", func(t *testing.T) {
		t.Parallel()
		// given
		f := newTranscriptFixture(t)
		f.writeConversation("-current/memory/MEMORY.md", "newer notes\n", recently)
		makeLink(t, "-current", filepath.Join(f.toolDir, "projects", "-former"))
		f.service.Seed(former, []byte("older notes\n"), recently, "laptop")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		current, _ := f.readConversation("-current/memory/MEMORY.md")
		assert.Equal(t, "newer notes\n", current)
		assert.Contains(t, f.service.Files, former)
		assert.Equal(t, 0, report.Pulled)
	})

	t.Run("should not drop a synced memory from the snapshot when its folder became a link", func(t *testing.T) {
		t.Parallel()
		// given
		f := renamed(t)
		f.service.Seed(former, []byte("older notes\n"), recently, "laptop")
		f.base.Base[former] = checksumOf("older notes\n")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		assert.Contains(t, f.service.Files, former)
		assert.Equal(t, checksumOf("older notes\n"), f.base.Base[former])
		assert.Equal(t, 0, report.DeletedRepo)
	})

	t.Run("should sync as usual when the conversations folder itself is a link", func(t *testing.T) {
		t.Parallel()
		// given
		f := newTranscriptFixture(t)
		projects := filepath.Join(f.toolDir, "projects")
		require.NoError(t, os.Remove(projects))
		makeLink(t, t.TempDir(), projects)
		f.writeConversation("-here/memory/MEMORY.md", "written here\n", recently)
		f.service.Seed("claude/-there/memory/MEMORY.md", []byte("written there\n"), recently, "laptop")

		// when
		report, err := f.sync(both)

		// then
		require.NoError(t, err)
		assert.Contains(t, f.service.Files, "claude/-here/memory/MEMORY.md")
		pulled, _ := f.readConversation("-there/memory/MEMORY.md")
		assert.Equal(t, "written there\n", pulled)
		assert.Equal(t, 1, report.Pushed)
		assert.Equal(t, 1, report.Pulled)
	})
}

func TestTranscriptSyncer_Sync_WithUnreadFiles(t *testing.T) {
	t.Parallel()

	both := commands.PersonalSyncOptions{Direction: entities.SyncBoth}
	recently := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	memory := "claude/-project/memory/MEMORY.md"

	for name, put := range unreadCases() {
		t.Run("should not drop a synced memory from the snapshot when it is now "+name, func(t *testing.T) {
			t.Parallel()
			// given
			f := newTranscriptFixture(t)
			f.base.Base[memory] = checksumOf("notes\n")
			f.service.Seed(memory, []byte("notes\n"), recently, "laptop")
			f.writeConversation("-other/memory/MEMORY.md", "other notes\n", recently)
			put(t, filepath.Join(f.toolDir, "projects", "-project", "memory", "MEMORY.md"))

			// when
			report, err := f.sync(both)

			// then
			require.NoError(t, err)
			assert.Contains(t, f.service.Files, memory, "every other device still syncs it")
			assert.Equal(t, checksumOf("notes\n"), f.base.Base[memory])
			assert.Equal(t, 0, report.DeletedRepo)
			assert.Equal(t, 1, report.Pushed, "the rest still syncs")
		})

		t.Run("should not replace the local memory when a snapshot copy is here as "+name, func(t *testing.T) {
			t.Parallel()
			// given
			f := newTranscriptFixture(t)
			local := filepath.Join(f.toolDir, "projects", "-project", "memory", "MEMORY.md")
			f.service.Seed(memory, []byte("from the snapshot\n"), recently, "laptop")
			f.service.Seed("claude/-other/memory/MEMORY.md", []byte("other notes\n"), recently, "laptop")
			put(t, local)

			// when
			report, err := f.sync(both)

			// then
			require.NoError(t, err)
			assert.NotContains(t, f.apply.StagedFiles, local)
			assert.NotContains(t, f.base.Base, memory, "a file left alone is not recorded as synced")
			assert.Equal(t, 1, report.Pulled, "the rest still syncs")
		})
	}

	t.Run(
		"should not drop anything from the snapshot when the conversations folder cannot be read",
		func(t *testing.T) {
			t.Parallel()
			// given
			f := newTranscriptFixture(t)
			f.base.Base[memory] = checksumOf("notes\n")
			f.service.Seed(memory, []byte("notes\n"), recently, "laptop")
			f.writeConversation("-project/memory/MEMORY.md", "notes\n", recently)
			withoutPermissions(t, filepath.Join(f.toolDir, "projects"))

			// when
			report, err := f.sync(both)

			// then
			require.NoError(t, err)
			assert.Contains(t, f.service.Files, memory)
			assert.Equal(t, 0, report.DeletedRepo)
		},
	)
}
