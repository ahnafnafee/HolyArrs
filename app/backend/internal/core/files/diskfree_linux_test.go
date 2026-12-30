package files

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestFreeBytes(t *testing.T) {
	// sshfs to a Mac: counts in 4 KiB, reads in 1 MiB.
	if n, err := freeBytes(&unix.Statfs_t{Blocks: 1000, Bavail: 100, Bsize: 1 << 20, Frsize: 4096}); err != nil || n != 100*4096 {
		t.Fatal(n, err)
	}
	if n, err := freeBytes(&unix.Statfs_t{Blocks: 1000, Bsize: 4096, Frsize: 4096}); err != nil || n != 0 {
		t.Fatal("a full disk is measured:", n, err)
	}
	if _, err := freeBytes(&unix.Statfs_t{Bsize: 4096, Frsize: 4096}); err == nil {
		t.Fatal("no size reported must be unknown")
	}
	if n, err := DiskFree(t.TempDir()); err != nil || n == 0 {
		t.Fatal(n, err)
	}
}
