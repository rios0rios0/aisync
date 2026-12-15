package doubles

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// workTreeExecuteBit is the owner execute bit, the one permission git
// records.
const workTreeExecuteBit fs.FileMode = 0o100

// WorkTreeGitRepository is an in-memory stand-in for a git clone: it keeps
// the files of the work tree as they were at the last commit and answers
// IsClean and ChangedFiles by comparing the tree with them, as git status
// does. The embedded MockGitRepository records every other call, and
// CommitAll fails with its CommitErr. Like an aisync clone, it leaves out
// git's own directory and aisync's device-local ".aisync" directory.
type WorkTreeGitRepository struct {
	MockGitRepository

	dir       string
	committed map[string]string
}

// NewWorkTreeGitRepository returns a clone of dir whose last commit is dir
// as it is now.
func NewWorkTreeGitRepository(dir string) (*WorkTreeGitRepository, error) {
	committed, err := workTreeFiles(dir)
	if err != nil {
		return nil, err
	}
	return &WorkTreeGitRepository{dir: dir, committed: committed}, nil
}

// IsClean reports whether the work tree matches the last commit.
func (r *WorkTreeGitRepository) IsClean() (bool, error) {
	changed, err := r.ChangedFiles()
	return len(changed) == 0, err
}

// ChangedFiles lists the slash-separated paths added, changed or deleted
// since the last commit, sorted.
func (r *WorkTreeGitRepository) ChangedFiles() ([]string, error) {
	current, err := workTreeFiles(r.dir)
	if err != nil {
		return nil, err
	}
	var changed []string
	for name, digest := range current {
		if r.committed[name] != digest {
			changed = append(changed, name)
		}
	}
	for name := range r.committed {
		if _, present := current[name]; !present {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// CommitAll records the commit and makes the work tree as it is now the last
// commit, unless CommitErr is set.
func (r *WorkTreeGitRepository) CommitAll(message string) error {
	if err := r.MockGitRepository.CommitAll(message); err != nil {
		return err
	}
	committed, err := workTreeFiles(r.dir)
	if err != nil {
		return err
	}
	r.committed = committed
	return nil
}

// workTreeFiles maps every regular file under dir, outside ".git" and
// ".aisync", to a digest of its content and of its owner execute bit, the
// one permission git records.
func workTreeFiles(dir string) (map[string]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files := make(map[string]string)
	err = fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if rel == ".aisync" || entry.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, readErr := root.ReadFile(filepath.FromSlash(rel))
		if readErr != nil {
			return readErr
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		sum := sha256.Sum256(content)
		digest := hex.EncodeToString(sum[:])
		if info.Mode().Perm()&workTreeExecuteBit != 0 {
			digest += "+x"
		}
		files[rel] = digest
		return nil
	})
	return files, err
}
