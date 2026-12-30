//go:build linux

package importer

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// renameat2 is unix.Renameat2; tests swap it to simulate blocked syscalls.
var renameat2 = unix.Renameat2

// renameNoReplace renames src to dst and never replaces an existing dst.
func renameNoReplace(src, dst string) error {
	err := renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) {
		return renameChecked(src, dst)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: err}
	}
	return nil
}
