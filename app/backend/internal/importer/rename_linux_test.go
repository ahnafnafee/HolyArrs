//go:build linux

package importer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRenameNoReplaceFallsBackOnEPERM(t *testing.T) {
	prev := renameat2
	renameat2 = func(int, string, int, string, uint) error { return unix.EPERM }
	t.Cleanup(func() { renameat2 = prev })

	dir := t.TempDir()
	src := filepath.Join(dir, "a.mkv")
	dst := filepath.Join(dir, "b.mkv")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RenameNoReplace(src, dst); err != nil {
		t.Fatalf("RenameNoReplace: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("source still exists: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "hello" {
		t.Fatalf("dst = %q, %v", got, err)
	}

	other := filepath.Join(dir, "other.mkv")
	if err := os.WriteFile(other, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RenameNoReplace(other, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected ErrExist when dst exists, got %v", err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "hello" {
		t.Fatalf("dst overwritten: %q, %v", got, err)
	}
	if got, err := os.ReadFile(other); err != nil || string(got) != "other" {
		t.Fatalf("other lost: %q, %v", got, err)
	}
}
