package importer

import (
	"errors"
	"io/fs"
	"os"
)

// RenameNoReplace renames src to dst and never replaces an existing dst.
func RenameNoReplace(src, dst string) error { return renameNoReplace(src, dst) }

// renameChecked renames src to dst unless dst exists. It is the fallback where
// the filesystem cannot rename without replacing (SMB, NFS, some FUSE mounts).
// A hard link is made first, since linking never replaces a file; only where
// links are not possible either does it check and then rename, which are not
// one step, so callers hold the files lock.
//
// dst is never removed. Once the link is made dst is a complete name of the
// file, and a failed remove of src may still have taken effect (NFS retry
// answered with NOENT, a FUSE layer reporting late), so dst can be the last
// name. When src is gone the move is done; otherwise both names stay and the
// error is reported. A later call finds the two names of one file and only
// drops src.
func renameChecked(src, dst string) error {
	err := os.Link(src, dst)
	if err == nil {
		if rerr := removeSource(src); rerr != nil {
			if _, serr := os.Lstat(src); errors.Is(serr, fs.ErrNotExist) {
				return nil
			}
			return rerr
		}
		return nil
	}
	if errors.Is(err, fs.ErrExist) {
		if sameFile(src, dst) {
			// Left by an earlier call whose remove failed: dst already
			// holds the file, so only the extra name goes.
			return removeSource(src)
		}
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrExist}
	}
	if _, lerr := os.Lstat(dst); lerr == nil {
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrExist}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return lerr
	}
	return os.Rename(src, dst)
}

// removeSource is os.Remove; tests swap it to fail after or without effect.
var removeSource = os.Remove

func sameFile(a, b string) bool {
	ai, err := os.Lstat(a)
	if err != nil || !ai.Mode().IsRegular() {
		return false
	}
	bi, err := os.Lstat(b)
	return err == nil && os.SameFile(ai, bi)
}
