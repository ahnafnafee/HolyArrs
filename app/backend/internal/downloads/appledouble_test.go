package downloads

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// #1118: a download saved to a Mac-shared folder carries "._" companions;
// they are never listed as files to import.
func TestFinishedSkipsAppleDouble(t *testing.T) {
	root := t.TempDir()
	job := filepath.Join(root, "Album")
	_ = os.MkdirAll(job, 0o755)
	for _, n := range []string{"01 a.flac", "._01 a.flac"} {
		_ = os.WriteFile(filepath.Join(job, n), []byte("x"), 0o644)
	}
	if _, files := readFinishedIn(context.Background(), Job{ContentPath: job}, nil, root); len(files) != 1 {
		t.Fatalf("want 1 file, got %v", files)
	}
}
