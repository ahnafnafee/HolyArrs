package importer

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A .mkv link to an extensionless file is followed only inside a folder
// listed in HOLYARRS_LINK_TARGETS; a root or the data folder there is ignored.
func TestLinkedFileLinkTargets(t *testing.T) {
	old, oldTargets, oldDir := FollowLinks, LinkTargets, dataDir()
	FollowLinks = true
	defer func() { FollowLinks, LinkTargets = old, oldTargets; SetDataDir(oldDir) }()
	root := t.TempDir()
	mount, other, data, dl := filepath.Join(root, "mnt", "infinidysk"), filepath.Join(root, "home"), filepath.Join(root, "config"), filepath.Join(root, "dl")
	ids := filepath.Join(mount, ".ids", "0", "1")
	for _, d := range []string{ids, other, data, dl} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	video, secret, db := filepath.Join(ids, "8f2c-uuid"), filepath.Join(other, "id_rsa"), filepath.Join(data, "holyarrs")
	for _, f := range []string{video, secret, db} {
		if err := os.WriteFile(f, []byte("x"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	good, evil, intoData := filepath.Join(dl, "DIG.S01E01.mkv"), filepath.Join(dl, "Evil.S01E01.mkv"), filepath.Join(dl, "Db.S01E01.mkv")
	if os.Symlink(video, good) != nil || os.Symlink(secret, evil) != nil || os.Symlink(db, intoData) != nil {
		t.Skip("links not available here")
	}
	SetDataDir(data)

	LinkTargets = nil
	if _, ok := LinkedFile(good); ok {
		t.Fatal("an extensionless target was followed with no LinkTargets")
	}
	LinkTargets = []string{"relative/mnt", string(filepath.Separator), data, mount}
	if _, ok := LinkedFile(good); !ok {
		t.Fatal("a link into a LinkTargets folder was refused")
	}
	if _, ok := LinkedFile(evil); ok {
		t.Fatal("a link outside the LinkTargets folders was followed")
	}
	if _, ok := LinkedFile(intoData); ok {
		t.Fatal("listing the data folder made a link into it followed")
	}
	// The 1.3.23 Library check: a Library link into the mount counts as inside.
	lib := filepath.Join(root, "library", "tv", "DIG", "Season 1")
	if err := os.MkdirAll(lib, 0o777); err != nil {
		t.Fatal(err)
	}
	placed := filepath.Join(lib, "DIG - S01E01.mkv")
	if err := os.Symlink(video, placed); err != nil {
		t.Fatal(err)
	}
	if !InsideRealFile(filepath.Join(root, "library", "tv"), placed) {
		t.Fatal("a Library link into a LinkTargets folder was taken as outside the Library")
	}
}

// A link refused for its target's name is logged once, naming the setting.
func TestLinkedFileLogsRefusalOnce(t *testing.T) {
	old, oldTargets := FollowLinks, LinkTargets
	FollowLinks, LinkTargets = true, nil
	defer func() { FollowLinks, LinkTargets = old, oldTargets }()
	root := t.TempDir()
	target, link := filepath.Join(root, "8f2c-uuid"), filepath.Join(root, "Show.S01E01.mkv")
	if err := os.WriteFile(target, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	if os.Symlink(target, link) != nil {
		t.Skip("links not available here")
	}
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	LinkedFile(link)
	LinkedFile(link)
	if n := strings.Count(buf.String(), "HOLYARRS_LINK_TARGETS"); n != 1 {
		t.Fatalf("logged %d times, want 1: %q", n, buf.String())
	}
}
