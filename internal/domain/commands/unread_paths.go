package commands

import (
	"io/fs"
	"os"
	"path/filepath"

	logger "github.com/sirupsen/logrus"
)

// unreadPaths tells which paths below dir hold something a scan of dir did not
// read: what lies in a linked folder, which the scan does not enter (see
// [walkRoot]), and every file and folder the scan reports with add.
//
// Merged as absent, such a path would be deleted from the other side, and so
// from every other device, if it synced before. Otherwise the other side's copy
// would replace it without a conflict, through the link when its folder is one.
// It is therefore out of scope in both directions, like an excluded path, and
// keeps its base entry for the day the scan reads it.
//
// dir itself may be a link: the scan and the writes both follow that one.
type unreadPaths struct {
	dir    string
	found  map[string]string // what the user can do about each path the scan reported
	links  map[string]bool   // whether each folder looked at so far is a link
	warned map[string]bool   // the paths the user was told about
}

// newUnreadPaths creates an unreadPaths for a scan of dir.
func newUnreadPaths(dir string) *unreadPaths {
	return &unreadPaths{
		dir:    dir,
		found:  make(map[string]string),
		links:  make(map[string]bool),
		warned: make(map[string]bool),
	}
}

// add records that the scan found rel, of the given type, but did not read it.
func (u *unreadPaths) add(rel string, mode fs.FileMode) {
	advice := "aisync could not read it. Make it readable to sync it"
	if mode&fs.ModeSymlink != 0 {
		advice = "it is a link, and aisync only follows relative links to files inside " + u.dir + ". " +
			"Replace it with a real file to sync it"
	}
	u.found[rel] = advice
}

// addReported records a path like add does, for a failure the user was already
// told about.
func (u *unreadPaths) addReported(rel string) {
	u.found[rel] = ""
	u.warned[rel] = true
}

// skip reports whether to leave out rel, a file the other side holds, and warns
// once about each path that is the reason.
func (u *unreadPaths) skip(rel string) bool {
	cause, advice := u.find(rel)
	if cause != "" && !u.warned[cause] {
		u.warned[cause] = true
		logger.Warnf("not syncing %s: %s, or exclude it on this device to hide this warning.",
			filepath.Join(u.dir, filepath.FromSlash(cause)), advice)
	}
	return cause != ""
}

// holds reports whether the scan did not read rel although it may be there.
func (u *unreadPaths) holds(rel string) bool {
	cause, _ := u.find(rel)
	return cause != ""
}

// find returns what kept the scan from reading rel, a slash-separated path
// relative to dir, and what the user can do about it. The cause is rel itself
// or the topmost folder above it that was not read, "." being dir. Both are
// empty when the scan read rel, or found nothing there.
func (u *unreadPaths) find(rel string) (string, string) {
	if advice, found := u.found["."]; found {
		return ".", advice
	}
	for end, char := range rel + "/" {
		if char != '/' {
			continue
		}
		at := rel[:end]
		if at != rel && u.isLinkedFolder(at) {
			return at, "it is a linked folder. Replace the link with a real folder to sync the personal files in it"
		}
		if advice, found := u.found[at]; found {
			return at, advice
		}
	}
	return "", ""
}

// isLinkedFolder reports whether folder is a symlink or a Windows junction,
// which Go describes as an irregular file, whatever it points to. It asks the
// file system rather than the scan because a write to a path in the folder goes
// wherever the file system leads it.
func (u *unreadPaths) isLinkedFolder(folder string) bool {
	link, known := u.links[folder]
	if !known {
		info, err := os.Lstat(filepath.Join(u.dir, filepath.FromSlash(folder)))
		link = err == nil && !info.IsDir() && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		u.links[folder] = link
	}
	return link
}
