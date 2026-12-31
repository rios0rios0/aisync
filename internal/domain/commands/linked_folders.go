package commands

import (
	"io/fs"
	"os"
	"path/filepath"

	logger "github.com/sirupsen/logrus"
)

// linkedFolders tells which paths below dir lie in a linked folder.
//
// The scan does not enter a linked folder (see [walkRoot]), so the files in it
// look absent on this device, yet a write to one of their paths goes through
// the link. Merged as absent, an older repo copy would replace what the link
// points to without a conflict, and a file synced before its folder became a
// link would be deleted from the repo, and so from every other device. A path
// in a linked folder is therefore out of scope on this device in both
// directions, like an excluded one, and keeps its base entry for the day a
// real folder replaces the link.
//
// dir itself may be a link: the scan and the writes both follow that one.
type linkedFolders struct {
	dir    string
	links  map[string]bool // whether each folder looked at so far is a link
	warned map[string]bool // links the user was told about
}

// newLinkedFolders creates a linkedFolders for the paths below dir.
func newLinkedFolders(dir string) *linkedFolders {
	return &linkedFolders{dir: dir, links: make(map[string]bool), warned: make(map[string]bool)}
}

// skip reports whether rel, a file the sync repo holds, lies in a linked
// folder here, and warns once about each folder that leaves a file out.
func (l *linkedFolders) skip(rel string) bool {
	link := l.holding(rel)
	if link == "" {
		return false
	}
	if !l.warned[link] {
		l.warned[link] = true
		logger.Warnf(
			"not syncing the personal files in %s: it is a linked folder. "+
				"Replace the link with a real folder to sync them, or exclude the folder on this device to hide this warning.",
			filepath.Join(l.dir, filepath.FromSlash(link)),
		)
	}
	return true
}

// holding returns the linked folder that rel, a slash-separated path relative
// to dir, lies in, or "" when every folder above it is a real one.
func (l *linkedFolders) holding(rel string) string {
	for end, char := range rel {
		if char == '/' && l.isLink(rel[:end]) {
			return rel[:end]
		}
	}
	return ""
}

// isLink reports whether folder is a symlink or a Windows junction, which Go
// describes as an irregular file, whatever it points to.
func (l *linkedFolders) isLink(folder string) bool {
	link, known := l.links[folder]
	if !known {
		info, err := os.Lstat(filepath.Join(l.dir, filepath.FromSlash(folder)))
		link = err == nil && !info.IsDir() && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		l.links[folder] = link
	}
	return link
}
