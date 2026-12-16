package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// foundByName is a title's found files by their base name.
func foundByName(t *testing.T, s *database.Store, titleID int64) map[string]mediafiles.File {
	t.Helper()
	fs, err := database.Select[mediafiles.File](context.Background(), s.Read(), "files",
		"origin = 'found' AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", titleID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]mediafiles.File{}
	for _, f := range fs {
		out[filepath.Base(f.RelativePath)] = f
	}
	return out
}

func reasonOf(f mediafiles.File) string {
	if f.LeftoverReason == nil {
		return ""
	}
	return *f.LeftoverReason
}

// Adopting a movie records the other videos of its folder at once: another
// copy gets a copy reason, a trailer is an extra, and the second part of a
// split movie (cd2) is no copy.
func TestAdoptRecordsExtraCopiesAtOnce(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	dir := filepath.Join(lf.Path, "Heat (1995)")
	writeFile(t, filepath.Join(dir, "Heat.1995.1080p.BluRay.mkv"), strings.Repeat("h", 50))
	writeFile(t, filepath.Join(dir, "Heat.1995.720p.WEB.mkv"), strings.Repeat("c", 20))
	writeFile(t, filepath.Join(dir, "Heat.1995.cd2.mkv"), strings.Repeat("p", 10))
	writeFile(t, filepath.Join(dir, "Heat-trailer.mkv"), "t")
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if res[0].Error != "" || res[0].TitleID == 0 {
		t.Fatalf("adopt %+v", res)
	}
	id := res[0].TitleID
	found := foundByName(t, s, id)
	if r := reasonOf(found["Heat.1995.720p.WEB.mkv"]); r != "movie_has_file" {
		t.Fatalf("copy reason %q, found %v", r, found)
	}
	if r := reasonOf(found["Heat.1995.cd2.mkv"]); r != "" {
		t.Fatalf("cd2 reason %q", r)
	}
	if r := reasonOf(found["Heat-trailer.mkv"]); r != "extra" {
		t.Fatalf("trailer reason %q", r)
	}
	ls, err := svc.Leftovers(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ls {
		if filepath.Base(l.RelativePath) == "Heat-trailer.mkv" && l.Reason != "extra" {
			t.Fatalf("trailer shown as %q", l.Reason)
		}
	}

	// A hard link of the linked file is no copy either.
	if err := os.Link(filepath.Join(dir, "Heat.1995.1080p.BluRay.mkv"), filepath.Join(dir, "Heat.1995.1080p.Link.mkv")); err != nil {
		t.Skip("no hard links here:", err)
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	found = foundByName(t, s, id)
	if f, ok := found["Heat.1995.1080p.Link.mkv"]; !ok || reasonOf(f) != "" {
		t.Fatalf("hard link %+v %v", f, ok)
	}
	if r := reasonOf(found["Heat.1995.720p.WEB.mkv"]); r != "movie_has_file" {
		t.Fatalf("copy reason after link %q", r)
	}
}

// A second folder of a movie in the same Library folder is recorded, at
// scan time, as extra copies of the Version there; scanning again adds
// nothing.
func TestScanRecordsSecondFolderCopies(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.1995.1080p.BluRay.mkv"), "h")
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	writeFile(t, filepath.Join(lf.Path, "Heat 1995 copy", "Heat.1995.2160p.mkv"), "c")
	writeFile(t, filepath.Join(lf.Path, "Heat 1995 copy", "Heat.1995.cd2.mkv"), "p")
	for range 2 {
		plan, err := PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		svc.recordPlanCopies(ctx, lf, &plan, domain.System)
		if c := byFolder(plan)["Heat 1995 copy"]; c.Status != "in_library" || !strings.Contains(c.Why, "extra copies") {
			t.Fatalf("scan %+v", c)
		}
	}
	found := foundByName(t, s, id)
	f, ok := found["Heat.1995.2160p.mkv"]
	if !ok || f.RelativePath != "Heat 1995 copy/Heat.1995.2160p.mkv" || reasonOf(f) != "movie_more_than_one" || len(found) != 1 {
		t.Fatalf("found %+v", found)
	}
	vs := versionsOf(t, s, id)
	if len(vs) != 1 || f.VersionID != vs[0].ID {
		t.Fatalf("versions %+v", vs)
	}
}

// Importing two folders of one movie in the same Library folder in one run
// records the second folder's videos as extra copies of the first.
func TestAdoptRecordsSecondFolderCopies(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.1995.1080p.BluRay.mkv"), "h")
	writeFile(t, filepath.Join(lf.Path, "Heat (1995) 2160p", "Heat.1995.2160p.mkv"), "c")
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}, {Folder: "Heat (1995) 2160p", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	if id == 0 || !strings.Contains(res[1].Error, "extra copies") {
		t.Fatalf("adopt %+v", res)
	}
	found := foundByName(t, s, id)
	f, ok := found["Heat.1995.2160p.mkv"]
	if !ok || reasonOf(f) != "movie_more_than_one" {
		t.Fatalf("found %+v", found)
	}
	if vs := versionsOf(t, s, id); len(vs) != 1 || f.VersionID != vs[0].ID {
		t.Fatalf("versions %+v", vs)
	}
}

// Deleting a leftover copy sends it to the holding folder without touching
// the movie's Slot, and a restore brings it back as present. A found file
// without a reason and a look-only folder keep theirs.
func TestRemoveLeftoverHoldsAndRestores(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	dir := filepath.Join(lf.Path, "Heat (1995)")
	writeFile(t, filepath.Join(dir, "Heat.1995.1080p.BluRay.mkv"), strings.Repeat("h", 50))
	writeFile(t, filepath.Join(dir, "Heat.1995.720p.WEB.mkv"), strings.Repeat("c", 20))
	writeFile(t, filepath.Join(dir, "Heat.1995.cd2.mkv"), strings.Repeat("p", 10))
	writeFile(t, filepath.Join(dir, "Heat.1995.480p.mkv"), strings.Repeat("d", 5))
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	found := foundByName(t, s, id)
	cp, part, other := found["Heat.1995.720p.WEB.mkv"], found["Heat.1995.cd2.mkv"], found["Heat.1995.480p.mkv"]
	if reasonOf(cp) == "" || reasonOf(part) != "" || reasonOf(other) == "" {
		t.Fatalf("found %+v", found)
	}
	var kept ErrFileKept
	if _, err := svc.RemoveLeftover(ctx, id, part.ID, domain.System); !errors.As(err, &kept) || !onDisk(lf, part.RelativePath) {
		t.Fatalf("no reason: %v", err)
	}
	p, err := svc.RemoveLeftover(ctx, id, cp.ID, domain.System)
	if err != nil || len(p.Held) != 1 || onDisk(lf, cp.RelativePath) {
		t.Fatalf("delete %+v %v", p, err)
	}
	if sl := slotsOf(t, s, id); len(sl) != 1 || sl[0].State != mediafiles.SlotInLibrary || sl[0].FileID == nil {
		t.Fatalf("slot %+v", sl)
	}
	r, _, err := svc.RestoreHeld(ctx, []int64{cp.ID}, "", domain.System)
	if err != nil || len(r) != 1 || r[0].Result != "restored" {
		t.Fatalf("restore %+v %v", r, err)
	}
	if f := fileRow(t, s, cp.ID); f.State != "present" || !onDisk(lf, cp.RelativePath) {
		t.Fatalf("restored %+v", f)
	}
	runSQL(t, s, "UPDATE library_folders SET look_only = 1 WHERE id = ?", lf.ID)
	if _, err := svc.RemoveLeftover(ctx, id, other.ID, domain.System); !errors.As(err, &kept) || !strings.Contains(kept.Why, "look-only") || !onDisk(lf, other.RelativePath) {
		t.Fatalf("look-only: %v", err)
	}
}

func TestPartFile(t *testing.T) {
	for _, c := range []struct {
		folder, rel string
		want        bool
	}{
		{"Heat (1995)", "Heat.1995.cd2.mkv", true},
		{"Heat (1995)", "Heat 1995 Disc 1.mkv", true},
		{"Heat (1995)", "Heat.1995.Part2.mkv", true},
		{"Heat (1995)", "Heat.1995.720p.mkv", false},
		{"The Departed (2006)", "The.Departed.2006.mkv", false},
		{"Harry Potter and the Deathly Hallows Part 2 (2011)", "Harry.Potter.Deathly.Hallows.Part.2.720p.mkv", false},
	} {
		if got := partFile(c.folder, c.rel); got != c.want {
			t.Errorf("partFile(%q, %q) = %v", c.folder, c.rel, got)
		}
	}
}
