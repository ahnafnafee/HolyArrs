package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// #1320: a genre folder of shows whose season folders carry the show's
// name is still read as a group, not as one show.
func TestShowFoldersTitledSeasons(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"Drama/Breaking Bad (2008)/Breaking Bad Season 01", "Fargo/Fargo Season 02", "Kids/Bluey/Bluey S01"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(p)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Drama/Breaking Bad (2008)", "Fargo", "Kids/Bluey"}
	if got := ShowFolders(root, ents); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
