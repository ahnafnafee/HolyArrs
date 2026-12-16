package importer

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestHoldPathPermissionDenied(t *testing.T) {
	const rootEnv = "HOLYARRS_TEST_HOLD_PATH_ROOT"
	if root := os.Getenv(rootEnv); root != "" {
		path, err := HoldPath(root, "movie.mkv", time.Now())
		if !errors.Is(err, fs.ErrPermission) || path != "" {
			t.Fatalf("holding path = %q, error = %v; want an empty path and permission error", path, err)
		}
		return
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o000); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chmod(root, 0o755); err != nil {
			t.Error(err)
		}
	}()
	if _, err := os.ReadDir(root); !errors.Is(err, fs.ErrPermission) {
		t.Skip("filesystem permissions do not deny access to this process")
	}
	runHoldPathErrorProbe(t, "TestHoldPathPermissionDenied", rootEnv, root)
}

func runHoldPathErrorProbe(t *testing.T, testName, rootEnv, root string) {
	t.Helper()
	// A child process bounds a regression that would otherwise loop forever.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+testName+"$", "-test.parallel=1")
	child.Env = append(os.Environ(), rootEnv+"="+root)
	output, err := child.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("holding-path lookup did not return its filesystem error before the deadline: %s", output)
	}
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, output)
	}
}

func TestHoldPathNonDirectoryError(t *testing.T) {
	const rootEnv = "HOLYARRS_TEST_HOLD_NON_DIRECTORY_ROOT"
	if root := os.Getenv(rootEnv); root != "" {
		path, err := HoldPath(root, "movie.mkv", time.Now())
		if !errors.Is(err, syscall.ENOTDIR) || path != "" {
			t.Fatalf("holding path = %q, error = %v; want an empty path and not-a-directory error", path, err)
		}
		return
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, HoldingDir), []byte("existing file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, HoldingDir, "probe", "movie.mkv")); !errors.Is(err, syscall.ENOTDIR) || errors.Is(err, os.ErrNotExist) {
		t.Skip("filesystem reports a non-directory lookup as not found (Windows), so holdPath never loops there")
	}
	runHoldPathErrorProbe(t, "TestHoldPathNonDirectoryError", rootEnv, root)
	if got, err := os.ReadFile(filepath.Join(root, HoldingDir)); err != nil || string(got) != "existing file" {
		t.Fatalf("existing file changed: %q %v", got, err)
	}
}

func TestHoldPathChoosesFirstFreeName(t *testing.T) {
	root := t.TempDir()
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	rel := "Movie/movie.mkv"
	base := filepath.Join(root, HoldingDir, "2026-01-02", "Movie", "movie.mkv")
	got, err := HoldPath(root, rel, at)
	if err != nil || got != base {
		t.Fatalf("free path = %q, error = %v; want %q", got, err, base)
	}
	if _, err := os.Stat(filepath.Join(root, HoldingDir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("choosing a path changed the filesystem: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base, []byte("original copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(base+".1", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".2", []byte("another copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = HoldPath(root, rel, at)
	if err != nil || got != base+".3" {
		t.Fatalf("collision path = %q, error = %v; want %q", got, err, base+".3")
	}
	if original, err := os.ReadFile(base); err != nil || string(original) != "original copy" {
		t.Fatalf("existing copy changed: %q %v", original, err)
	}
	if _, err := os.Lstat(got); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("returned path is occupied or was created: %v", err)
	}
}
