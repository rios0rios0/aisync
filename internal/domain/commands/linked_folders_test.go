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

// linkFolder makes link a symlink to target, creating the folder it lies in.
func linkFolder(t *testing.T, target, link string) {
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
		linkFolder(t, elsewhere, filepath.Join(f.toolDir, "rules"))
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
		linkFolder(t, t.TempDir(), filepath.Join(f.toolDir, "rules"))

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
		linkFolder(t, t.TempDir(), link)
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
		linkFolder(t, "current", filepath.Join(f.toolDir, "rules", "former"))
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
		linkFolder(t, filepath.Join(t.TempDir(), "gone"), filepath.Join(f.toolDir, "rules"))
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
		linkFolder(t, t.TempDir(), link)
		f.writeRepo("rules/go.md", "go rules")
		f.writeRepo("rules/java.md", "java rules")
		warnings := recordWarnings(f.toolDir)

		// when
		_, err := f.sync(both)

		// then
		require.NoError(t, err)
		require.Len(t, warnings.messages, 1)
		assert.Contains(t, warnings.messages[0], link)
	})

	t.Run("should not warn when this device excludes the linked folder", func(t *testing.T) {
		t.Parallel()
		// given
		f := newSyncFixture(t)
		linkFolder(t, t.TempDir(), filepath.Join(f.toolDir, "rules"))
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
		linkFolder(t, f.toolDir, link)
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
		linkFolder(t, filepath.Join(projects, "-current", "memory"), filepath.Join(projects, "-former", "memory"))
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
		linkFolder(t, t.TempDir(), projects)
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
