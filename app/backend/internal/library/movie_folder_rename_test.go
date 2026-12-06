package library

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func setFolderPattern(t *testing.T, s *database.Store, p string) {
	t.Helper()
	ns, err := mediafiles.ReadNaming(context.Background(), s.Read())
	if err != nil {
		t.Fatal(err)
	}
	ns.FolderPattern = p
	if err := mediafiles.PutNamingSettings(context.Background(), s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
}

// When the folder pattern holds quality words, Rename files renames the
// movie folder to match the file (an upgrade), with its subtitle, and the
// Version's folder follows. Moved once: the next preview has nothing to do.
func TestRenameMovieFolderFollowsQualityWords(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	setFolderPattern(t, s, "{title} ({year}) {quality}")
	putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
	writeFile(t, filepath.Join(lf.Path, "Dune - Part Two (2024)", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.en.srt"), "sub")
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 {
		t.Fatalf("%+v %v", plan, err)
	}
	want := "Dune - Part Two (2024) 2160p BluRay"
	if d := filepath.ToSlash(filepath.Dir(plan[0].To)); d != want {
		t.Fatalf("folder %q, want %q", d, want)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
	if vs[0].FolderName != want {
		t.Fatalf("version folder %q", vs[0].FolderName)
	}
	if !exists(filepath.Join(lf.Path, want, want+".en.srt")) {
		t.Fatal("subtitle did not follow")
	}
	if exists(filepath.Join(lf.Path, "Dune - Part Two (2024)")) {
		t.Fatal("old folder left behind")
	}
	if again, _ := PlanRename(ctx, s.Read(), []int64{id}); len(again) != 0 {
		t.Fatalf("again %+v", again)
	}
}

// The folder stays when the pattern holds no file words (an adopted folder
// keeps its own name), when the new name is already taken, when the folder
// holds another video (also inside a folder that is not an extras folder),
// and in a look-only folder.
// Each kept folder says why (#1502).
func TestRenameMovieFolderStays(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		folder  string
		prep    func(t *testing.T, root string)
		why     string
	}{
		{"no file words", "{title} ({year})", "My own Dune folder", nil, ""},
		{"name taken", "{title} ({year}) {quality}", "Dune - Part Two (2024)", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, "Dune - Part Two (2024) 2160p BluRay", "other.mkv"), "x")
		}, "is already there"},
		{"video in an unknown folder", "{title} ({year}) {quality}", "Dune - Part Two (2024)", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, "Dune - Part Two (2024)", "Old", "Dune.2021.mkv"), "x")
		}, "Old/Dune.2021.mkv"},
		{"another video", "{title} ({year}) {quality}", "Dune - Part Two (2024)", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, "Dune - Part Two (2024)", "Dune.Part.Two.2024.1080p.mkv"), "x")
		}, "Dune.Part.Two.2024.1080p.mkv"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			ctx := context.Background()
			id, _ := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
			setFolderPattern(t, s, c.pattern)
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE versions SET folder_name = ? WHERE title_id = ?", c.folder, id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			putFile(t, s, lf, id, c.folder+"/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
			if c.prep != nil {
				c.prep(t, lf.Path)
			}
			plan, err := PlanRename(ctx, s.Read(), []int64{id})
			if err != nil {
				t.Fatal(err)
			}
			for _, st := range plan {
				if d := filepath.ToSlash(filepath.Dir(st.To)); st.To != "" && d != c.folder {
					t.Fatalf("folder moved to %q", d)
				}
			}
			if c.why != "" && (len(plan) != 1 || !strings.Contains(plan[0].FolderKept, c.why)) {
				t.Fatalf("no reason with %q: %+v", c.why, plan)
			}
		})
	}
}

// A power cut after the file moved but before the new name was saved: the
// next start finishes it and the Version's folder still follows.
func TestRenameMovieFolderPowerCut(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id, _ := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	setFolderPattern(t, s, "{title} ({year}) {quality}")
	putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	renameCrash = func(at string) error {
		if at == "after_move" {
			return errors.New("power cut")
		}
		return nil
	}
	_, err := svc.ApplyRename(ctx, plan, 0, domain.System)
	renameCrash = nil
	if err == nil {
		t.Fatal("no crash")
	}
	if n, err := svc.RecoverRenames(ctx, domain.System); err != nil || n != 1 {
		t.Fatalf("recovered %d %v", n, err)
	}
	vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
	if vs[0].FolderName != "Dune - Part Two (2024) 2160p BluRay" {
		t.Fatalf("version folder %q", vs[0].FolderName)
	}
}

// After an upgrade is imported, the folder rename is queued on its own:
// only when the folder would move, and never with Rename on import off.
func TestFollowFolderAfterImport(t *testing.T) {
	for _, c := range []struct {
		name    string
		pattern string
		rename  bool
		queued  int
	}{
		{"quality words", "{title} ({year}) {quality}", true, 1},
		{"no file words", "{title} ({year})", true, 0},
		{"rename on import off", "{title} ({year}) {quality}", false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			ctx := context.Background()
			id, _ := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
			svc := &Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Now: func() time.Time { return now }}
			if c.queued > 0 {
				svc, _ = folderCheckQueue(t, s, "") // a running queue: the rename really happens
			}
			ns, _ := mediafiles.ReadNaming(ctx, s.Read())
			ns.FolderPattern, ns.RenameOnImport = c.pattern, c.rename
			if err := mediafiles.PutNamingSettings(ctx, s, ns, domain.System); err != nil {
				t.Fatal(err)
			}
			putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
			slot := slotsOf(t, s, id)[0].ID
			var dl int64
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'qb', 'qbittorrent', 'torrent', 'http://x')`); err != nil {
					return err
				}
				r, err := tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, state, started_by)
					VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', (SELECT MIN(id) FROM downloaders), ?, 'a', 'finished', '{}')`, "["+strconv.FormatInt(slot, 10)+"]")
				if err != nil {
					return err
				}
				dl, err = r.LastInsertId()
				return err
			}); err != nil {
				t.Fatal(err)
			}
			svc.FollowFolderAfterImport(ctx, dl)
			var n int
			_ = s.Read().QueryRow("SELECT COUNT(*) FROM jobs WHERE kind = ?", KindRename).Scan(&n)
			if n != c.queued {
				t.Fatalf("queued %d, want %d", n, c.queued)
			}
			if c.queued == 0 {
				return
			}
			want := "Dune - Part Two (2024) 2160p BluRay"
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
				if vs[0].FolderName == want && exists(filepath.Join(lf.Path, want)) && !exists(filepath.Join(lf.Path, "Dune - Part Two (2024)")) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("folder did not follow: %q", vs[0].FolderName)
				}
			}
		})
	}
}

// Two copies of one movie that would get the same new folder name: only the
// first moves; the other keeps its folder, so no folder holds two copies.
func TestRenameMovieFolderTwoCopiesOneName(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id, _ := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	setFolderPattern(t, s, "{title} ({year}) {quality}")
	putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune.Part.Two.2024.1080p.BluRay.x264-A.mkv", "Dune.Part.Two.2024.1080p.BluRay.x264-A", "imported")
	v2, err := AddVersion(ctx, s, id, VersionInput{Label: "Second", FolderName: "Dune copy", LibraryFolderID: lf.ID, Edition: "Extended"}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	rel, release := "Dune copy/Dune.Part.Two.2024.Extended.1080p.BluRay.x264-B.mkv", "Dune.Part.Two.2024.Extended.1080p.BluRay.x264-B"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
	sl := slotsOf(t, s, id)
	f := mediafiles.File{SlotIDs: []int64{sl[0].ID}, VersionID: v2.ID, RelativePath: rel, Size: 10, AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]int{}
	for _, st := range plan {
		if st.To != "" {
			dirs[filepath.ToSlash(filepath.Dir(st.To))]++
		}
	}
	for d, n := range dirs {
		if n > 1 {
			t.Fatalf("%d copies planned into %q: %+v", n, d, plan)
		}
	}
}

// Group by genre on and the folder renamed inside its genre folder: the
// old folder, left with only HolyArrs' own ID file, is removed.
func TestRenameGroupedMovieFolderLeavesNothing(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	m := dune
	m.Genres = []string{"Science Fiction"}
	groupByGenre(t, s, true)
	id, _ := AddMovie(ctx, s, m, AddOptions{}, nil, now, domain.System)
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	setFolderPattern(t, s, "{title} ({year}) {quality}")
	old := "Science Fiction/Dune - Part Two (2024)"
	putFile(t, s, lf, id, old+"/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(old), movieNFOName), idFileMark)
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	if len(plan) != 1 || filepath.ToSlash(filepath.Dir(plan[0].To)) != "Science Fiction/Dune - Part Two (2024) 2160p BluRay" {
		t.Fatalf("plan %+v", plan)
	}
	if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(lf.Path, filepath.FromSlash(old))) {
		t.Fatal("old folder left behind")
	}
}

// #1502: a movie folder with the usual extras (.nfo, artwork, an Extras
// folder, a sample, a subtitle under another name) moves with them all, and
// the old folder is gone.
func TestRenameMovieFolderTakesItsExtras(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	setFolderPattern(t, s, "{title} ({year}) {quality}")
	old := "Dune - Part Two (2024)"
	putFile(t, s, lf, id, old+"/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
	extras := []string{"movie.nfo", "poster.jpg", "fanart.jpg", "Extras/making of.mkv", "Featurettes/cast.mkv", "sample.mkv", "Dune.Part.Two.2024.English.srt", ".DS_Store",
		"notes.txt", "MOVIE.NFO.bak", "Dune-trailer.mp4", "Notes/readme.txt", "theme.mp3"}
	for _, e := range extras {
		writeFile(t, filepath.Join(lf.Path, old, filepath.FromSlash(e)), "x")
	}
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil || len(plan) != 1 || plan[0].FolderKept != "" {
		t.Fatalf("%+v %v", plan, err)
	}
	want := "Dune - Part Two (2024) 2160p BluRay"
	if d := filepath.ToSlash(filepath.Dir(plan[0].To)); d != want {
		t.Fatalf("folder %q, want %q", d, want)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	for _, e := range extras {
		if !exists(filepath.Join(lf.Path, want, filepath.FromSlash(e))) {
			t.Fatalf("%s did not follow", e)
		}
	}
	if exists(filepath.Join(lf.Path, old)) {
		t.Fatal("old folder left behind")
	}
}

// The app stops after the video moved but before the rest of its old
// folder followed: the next rename (or start) moves the leftovers and
// removes the old folder. A folder holding a video again is left alone.
func TestRenameMovieFolderCatchesUpAfterCut(t *testing.T) {
	for _, c := range []struct {
		name           string
		video, tracked bool
	}{{"leftovers follow", false, false}, {"a video keeps it", true, false}, {"a listed file stays", false, true}} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			ctx := context.Background()
			id, _ := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
			svc := &Service{Store: s, Now: func() time.Time { return now }}
			setFolderPattern(t, s, "{title} ({year}) {quality}")
			old, want := "Dune - Part Two (2024)", "Dune - Part Two (2024) 2160p BluRay"
			putFile(t, s, lf, id, old+"/Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
			plan, _ := PlanRename(ctx, s.Read(), []int64{id})
			if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
				t.Fatal(err)
			}
			// As if the app had stopped before the extras moved.
			writeFile(t, filepath.Join(lf.Path, old, "movie.nfo"), "x")
			writeFile(t, filepath.Join(lf.Path, old, "Extras", "making of.mkv"), "x")
			if c.video {
				writeFile(t, filepath.Join(lf.Path, old, "Another.Movie.2020.mkv"), "x")
			}
			if c.tracked {
				// A subtitle whose own rename failed: its row still points here.
				sub := putFile(t, s, lf, id, old+"/Dune.Part.Two.2024.en.srt", "Dune.Part.Two.2024", "imported")
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE files SET role = 'subtitle' WHERE relative_path = ?", sub.RelativePath)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := svc.RecoverRenames(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if c.tracked {
				if !exists(filepath.Join(lf.Path, old, "Dune.Part.Two.2024.en.srt")) || !exists(filepath.Join(lf.Path, want, "movie.nfo")) {
					t.Fatal("the listed subtitle moved, or the rest did not")
				}
				return
			}
			if got := exists(filepath.Join(lf.Path, want, "movie.nfo")); got == c.video {
				t.Fatalf("movie.nfo moved: %v", got)
			}
			if got := exists(filepath.Join(lf.Path, old)); got != c.video {
				t.Fatalf("old folder there: %v", got)
			}
		})
	}
}
