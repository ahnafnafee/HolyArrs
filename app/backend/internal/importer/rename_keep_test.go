package importer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func swapRemove(t *testing.T, f func(string) error) {
	t.Helper()
	old := removeSource
	removeSource = f
	t.Cleanup(func() { removeSource = old })
}

// #1847: the remove took effect but answered with an error (NFS retry, late
// FUSE error). dst is the last name of the file and must stay; the move is done.
func TestRenameCheckedRemoveErrorButDone(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	write(t, src, 10)
	swapRemove(t, func(p string) error { _ = os.Remove(p); return syscall.EIO })
	if err := renameChecked(src, dst); err != nil {
		t.Fatalf("move that took effect reported %v", err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() != 10 {
		t.Fatalf("the moved file was lost: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("source: %v", err)
	}
}

// The remove failed without effect: both names stay, the error is reported,
// and a later call finishes the move by dropping only the extra name.
func TestRenameCheckedRemoveErrorKeepsBoth(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	write(t, src, 10)
	swapRemove(t, func(string) error { return syscall.EACCES })
	if err := renameChecked(src, dst); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("want the remove error, got %v", err)
	}
	for _, p := range []string{src, dst} {
		if fi, err := os.Stat(p); err != nil || fi.Size() != 10 {
			t.Fatalf("%s: %v", p, err)
		}
	}
	removeSource = os.Remove
	if err := renameChecked(src, dst); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("retry left the source: %v", err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() != 10 {
		t.Fatalf("retry lost the file: %v", err)
	}
}

// A different file at dst is still refused and both stay untouched.
func TestRenameCheckedOtherFileAtTarget(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	write(t, src, 10)
	write(t, dst, 3)
	swapRemove(t, func(string) error { t.Fatal("removed something"); return nil })
	if err := renameChecked(src, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v", err)
	}
	if fi, _ := os.Stat(src); fi.Size() != 10 {
		t.Error("source changed")
	}
	if fi, _ := os.Stat(dst); fi.Size() != 3 {
		t.Error("target replaced")
	}
}

// After a half-done move another app puts a new file at the source name. The
// retry must refuse and delete nothing: that file is not ours.
func TestRenameCheckedNewFileAtSourceAfterHalfMove(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	write(t, src, 10)
	swapRemove(t, func(string) error { return syscall.EACCES })
	_ = renameChecked(src, dst)
	removeSource = os.Remove
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	write(t, src, 4)
	if err := renameChecked(src, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v", err)
	}
	if fi, err := os.Stat(src); err != nil || fi.Size() != 4 {
		t.Fatalf("the other app's file was touched: %v", err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() != 10 {
		t.Fatalf("the moved file was lost: %v", err)
	}
}

// An import move whose source cannot be removed (read-only download folder,
// file locked on Windows) used to undo the link and fall back to a hardlink.
// Now the link stays: the import counts it as placed by hardlink, not as a
// file that appeared at the target.
func TestImportMoveSourceNotRemovablePlacesHardlink(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "dl", "a.mkv"), filepath.Join(dir, "lib", "Movie (2020)", "Movie (2020).mkv")
	write(t, src, 10)
	swapRemove(t, func(string) error { return syscall.EACCES })
	res := Execute([]mediafiles.PlanStep{{SourceFile: src, TargetPath: dst, Method: "hardlink", Move: true}}, Ops{Move: renameChecked})
	if len(res) != 1 || res[0].Outcome != "placed" || res[0].PlacedBy != "hardlink" {
		t.Fatalf("got %+v", res)
	}
	for _, p := range []string{src, dst} {
		if fi, err := os.Stat(p); err != nil || fi.Size() != 10 {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
