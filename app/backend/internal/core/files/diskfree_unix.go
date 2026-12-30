//go:build unix

package files

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// DiskFree returns the bytes free to this user on dir's disk.
func DiskFree(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return freeBytes(&st)
}

// freeBytes fails for a folder share that answers without giving any size:
// its zero means "unknown", not "full".
func freeBytes(st *unix.Statfs_t) (uint64, error) {
	if st.Blocks == 0 {
		return 0, errors.New("the folder does not report its size")
	}
	return uint64(st.Bavail) * blockUnit(st), nil
}

// OnSameVolume reports whether a and b are on one device.
func OnSameVolume(a, b string) (bool, error) {
	fa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return fa.Sys().(*syscall.Stat_t).Dev == fb.Sys().(*syscall.Stat_t).Dev, nil
}
