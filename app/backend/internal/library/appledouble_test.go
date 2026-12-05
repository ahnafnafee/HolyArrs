package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScansSkipAppleDouble(t *testing.T) {
	lib := t.TempDir()
	d := filepath.Join(lib, "Band", "Album")
	_ = os.MkdirAll(d, 0o755)
	for _, n := range []string{"01 a.flac", "._01 a.flac", "ep.mkv", "._ep.mkv"} {
		_ = os.WriteFile(filepath.Join(d, n), []byte("x"), 0o644)
	}
	if got := listAudio(lib, "Band", 100); len(got) != 1 {
		t.Fatalf("audio: want 1, got %v", got)
	}
	if got := listVideos(lib, "Band"); len(got) != 1 {
		t.Fatalf("video: want 1, got %v", got)
	}
	c := filepath.Join(lib, "Films")
	_ = os.MkdirAll(c, 0o755)
	for _, n := range []string{"Alien (1979).mkv", "Aliens (1986).mkv", "._Alien (1979).mkv", "._Aliens (1986).mkv"} {
		_ = os.WriteFile(filepath.Join(c, n), []byte("x"), 0o644)
	}
	if got := collectionFiles(c); len(got) != 2 {
		t.Fatalf("collection: want 2, got %v", got)
	}
}
