package importer

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
)

// checkedFiles is how the files looked when the plugins were asked, by path.
type checkedFiles map[string]fs.FileInfo

// take notes each path; one that cannot be read is noted as missing.
func (c checkedFiles) take(paths ...[]string) {
	for _, list := range paths {
		for _, p := range list {
			fi, _ := os.Stat(p)
			if fi != nil {
				os.SameFile(fi, fi) // Windows reads the identity late: read it now
			}
			c[p] = fi
		}
	}
}

// same reports whether every file is still the one that was noted, unchanged
// since, and nothing in importing is new. It reads no contents: a large video
// would be read twice for every import.
func (c checkedFiles) same(importing []string) bool {
	for _, p := range importing {
		if _, ok := c[p]; !ok {
			return false
		}
	}
	for p, was := range c {
		is, _ := os.Stat(p)
		if (was == nil) != (is == nil) {
			return false
		}
		if was == nil || was.IsDir() {
			continue
		}
		if !os.SameFile(was, is) || was.Size() != is.Size() || !was.ModTime().Equal(is.ModTime()) || changeTime(was) != changeTime(is) {
			return false
		}
	}
	return true
}

// marks are the files as noted, in a form a waiting import Job keeps between
// asks: a plugin that answered wait may answer from what it saw first.
func (c checkedFiles) marks() map[string]string {
	out := make(map[string]string, len(c))
	for p, fi := range c {
		if fi == nil {
			out[p] = "missing"
		} else if !fi.IsDir() {
			out[p] = fmt.Sprintf("%d/%d/%d/%d", fi.Size(), fi.ModTime().UnixNano(), changeTime(fi), fileNumber(fi))
		}
	}
	return out
}

// sameMarks says the files are as first noted: none changed, none came or went.
func sameMarks(first, now map[string]string) bool { return maps.Equal(first, now) }
