package importer

import (
	"os"
	"path/filepath"
	"testing"
)

// A download that is a link into the data folder is not a media file, while
// a link to a file elsewhere (a streaming mount) still is.
func TestLinkedFileRefusesDataFolder(t *testing.T) {
	old, oldDir := FollowLinks, dataDir()
	FollowLinks = true
	defer func() { FollowLinks = old; SetDataDir(oldDir) }()
	root := t.TempDir()
	data, media, dl := filepath.Join(root, "config"), filepath.Join(root, "mount"), filepath.Join(root, "dl")
	for _, d := range []string{data, media, dl} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	db, mkv := filepath.Join(data, "holyarrs.db"), filepath.Join(media, "m.mkv")
	for _, f := range []string{db, mkv} {
		if err := os.WriteFile(f, []byte("x"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	evil, good := filepath.Join(dl, "Some.Movie.2020.mkv"), filepath.Join(dl, "Good.Movie.2021.mkv")
	if os.Symlink(db, evil) != nil || os.Symlink(mkv, good) != nil {
		t.Skip("links not available here")
	}
	SetDataDir(data)
	if _, ok := LinkedFile(evil); ok {
		t.Fatal("a link into the data folder was taken for a media file")
	}
	// A chain of links still ends in the data folder.
	hop, chain := filepath.Join(media, "hop.mkv"), filepath.Join(dl, "Chain.Movie.2022.mkv")
	if os.Symlink(evil, hop) == nil && os.Symlink(hop, chain) == nil {
		if _, ok := LinkedFile(chain); ok {
			t.Fatal("a chain of links into the data folder was taken for a media file")
		}
	}
	SetDataDir("")
	if _, ok := LinkedFile(evil); ok {
		t.Fatal("a .mkv link to a .db file was taken for a media file")
	}
	if _, ok := LinkedFile(good); !ok {
		t.Fatal("a link to a file on a mount was refused")
	}
}
