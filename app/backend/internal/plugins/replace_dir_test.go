package plugins

import (
	"os"
	"path/filepath"
	"testing"
)

// A plugin hands back only a folder inside one it may write: never the whole
// folder, one outside it, or one in a folder it may only read.
func TestReplaceDirIn(t *testing.T) {
	root := t.TempDir()
	out, media := filepath.Join(root, "out"), filepath.Join(root, "media")
	for _, d := range []string{filepath.Join(out, "dl-1"), filepath.Join(media, "dl-1")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(out, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	grants := []GrantedFolder{{Name: "out", Path: out, Mode: FolderReadWrite}, {Name: "media", Path: media, Mode: FolderRead}}
	for _, c := range []struct {
		folder, rel string
		ok          bool
	}{
		{"out", "dl-1", true},
		{"out", ".", false},
		{"out", "", false},
		{"out", "../media/dl-1", false},
		{"out", filepath.Join(media, "dl-1"), false},
		{"out", "file", false},
		{"out", "gone", false},
		{"media", "dl-1", false},
		{"other", "dl-1", false},
	} {
		if _, err := replaceDirIn(grants, c.folder, c.rel); (err == nil) != c.ok {
			t.Errorf("replaceDirIn(%q, %q) err %v, want ok %v", c.folder, c.rel, err, c.ok)
		}
	}
}
