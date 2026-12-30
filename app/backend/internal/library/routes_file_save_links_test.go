package library

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// Save follows a link exactly when the Library reads the file behind it.
func TestFileSaveFollowsTheLinksTheLibraryReads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need extra rights on Windows")
	}
	g := newSaveRig(t)
	dir, base := filepath.Join(g.root, g.dir), t.TempDir()
	ids, named := filepath.Join(base, "ids"), filepath.Join(base, "named")
	oldFollow, oldTargets := importer.FollowLinks, importer.LinkTargets
	t.Cleanup(func() { importer.FollowLinks, importer.LinkTargets = oldFollow, oldTargets })
	writeFile(t, filepath.Join(ids, "a1"), "by id")
	writeFile(t, filepath.Join(named, "Film.mkv"), "by name")
	writeFile(t, filepath.Join(named, "Song.flac"), "song")
	writeFile(t, filepath.Join(named, "notes.txt"), "notes")
	writeFile(t, filepath.Join(dir, "real.mkv"), "inside")
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	back, err := filepath.Rel(dir, filepath.Join(ids, "a1"))
	if err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(ids, "a1"), "id.mkv")
	link(back, "relative.mkv")
	link("relative.mkv", "chain.mkv")
	link(filepath.Join(named, "Film.mkv"), "named.mkv")
	link(filepath.Join(named, "Song.flac"), "song.flac")
	link(filepath.Join(dir, "real.mkv"), "absolute.mkv")
	link(filepath.Join(named, "notes.txt"), "notes.mkv")
	link(named, "folder")
	link(dir, "again")
	link(filepath.Join(base, "gone.mkv"), "dead.mkv")
	link("loop.mkv", "loop.mkv")
	link(named, "adir.mkv")

	// The Library folder may be a link itself.
	if err := os.Rename(g.root, g.root+"-real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(g.root+"-real", g.root); err != nil {
		t.Fatal(err)
	}

	const always, following, listed, never = 0, 1, 2, 3 // what has to be on
	for _, c := range []struct {
		name, body string
		needs      int
	}{
		{"id.mkv", "by id", listed},
		{"relative.mkv", "by id", listed},
		{"chain.mkv", "by id", listed},
		{"named.mkv", "by name", following},
		{"song.flac", "song", following},
		{"absolute.mkv", "inside", following},
		{"again/real.mkv", "inside", always},
		{"notes.mkv", "", never},
		{"folder/Film.mkv", "", never},
		{"dead.mkv", "", never},
		{"loop.mkv", "", never},
		{"adir.mkv", "", never},
	} {
		rel := g.dir + "/" + c.name
		id := g.record(rel, "main", "present")
		for on, set := range []func(){
			func() { importer.FollowLinks, importer.LinkTargets = false, []string{ids} },
			func() { importer.FollowLinks, importer.LinkTargets = true, nil },
			func() { importer.FollowLinks, importer.LinkTargets = true, []string{ids} },
		} {
			set()
			want := on >= c.needs
			if _, fi := libraryFile(g.root, rel); (fi != nil) != want {
				t.Errorf("%s, setting %d: the Library reads it: %v, want %v", c.name, on, fi != nil, want)
			}
			w := g.get("GET", id, nil, nil)
			if !want {
				g.notFound(c.name, w)
			} else if w.Code != 200 || w.Body.String() != c.body {
				t.Errorf("%s, setting %d: %d %q, want %q", c.name, on, w.Code, w.Body.String(), c.body)
			}
		}
	}
}

// A share can show the data folder a second time. No link may save the
// database or the key file from there, whatever is listed.
func TestFileSaveNeverSavesOwnData(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need extra rights on Windows")
	}
	g := newSaveRig(t)
	dir, base := filepath.Join(g.root, g.dir), t.TempDir()
	data, share := filepath.Join(base, "data"), filepath.Join(base, "share")
	oldFollow, oldTargets := importer.FollowLinks, importer.LinkTargets
	t.Cleanup(func() {
		importer.FollowLinks, importer.LinkTargets = oldFollow, oldTargets
		importer.SetDataDir("")
	})
	importer.FollowLinks, importer.LinkTargets = true, []string{share}
	importer.SetDataDir(data)
	t.Setenv("HOLYARRS_MASTER_KEY_FILE", filepath.Join(share, "master.key"))
	writeFile(t, filepath.Join(data, "holyarrs.db"), "database")
	writeFile(t, filepath.Join(share, "master.key"), "key")
	writeFile(t, filepath.Join(share, "film"), "film")
	// A hard link stands in for the second mount: the same file, another path.
	if err := os.Link(filepath.Join(data, "holyarrs.db"), filepath.Join(share, "copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"db.mkv": "copy", "key.mkv": "master.key", "film.mkv": "film"} {
		if err := os.Symlink(filepath.Join(share, to), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	g.notFound("database", g.get("GET", g.record(g.dir+"/db.mkv", "main", "present"), nil, nil))
	g.notFound("key file", g.get("GET", g.record(g.dir+"/key.mkv", "main", "present"), nil, nil))
	if w := g.get("HEAD", g.record(g.dir+"/film.mkv", "main", "present"), nil, nil); w.Code != 200 || w.Header().Get("Content-Length") != "4" {
		t.Fatalf("a film beside them: %d %v", w.Code, w.Header())
	}
}
