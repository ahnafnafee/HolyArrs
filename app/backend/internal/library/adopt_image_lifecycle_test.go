package library

import (
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// imageMovie is a movie whose look-only folder holds the named files, after
// one rescan. dir is the folder on disk.
func imageMovie(t *testing.T, files ...string) (svc *Service, s *database.Store, id int64, dir string) {
	t.Helper()
	svc, s, id, rel := movieWithFoundCopy(t, "")
	_, lf := folderOfMovie(t, s, id)
	dir = filepath.Join(lf.Path, filepath.FromSlash(path.Dir(rel)))
	if err := os.Remove(filepath.Join(lf.Path, filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		writeFile(t, filepath.Join(dir, f), "disc "+f)
	}
	setLookOnly(t, s, lf.ID, true)
	rescanAll(t, svc)
	return svc, s, id, dir
}

func setLookOnly(t *testing.T, s *database.Store, lfID int64, on bool) {
	t.Helper()
	if _, err := UpdateFolder(context.Background(), s, lfID, FolderChange{LookOnly: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
}

func rescanAll(t *testing.T, svc *Service) {
	t.Helper()
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
}

// linkedFile is the file the movie's Slot holds, nil for none.
func linkedFile(t *testing.T, s *database.Store, id int64) *mediafiles.File {
	t.Helper()
	sl := slotsOf(t, s, id)[0]
	if sl.FileID == nil {
		return nil
	}
	var f mediafiles.File
	if err := database.Get(context.Background(), s.Read(), "files", *sl.FileID, &f); err != nil {
		t.Fatal(err)
	}
	return &f
}

// An image stays a disc image whatever is read or recorded later: another
// app writes it again, or the import records what Radarr knew of it.
func TestDiscImageKeepsItsSource(t *testing.T) {
	for _, c := range []struct{ name, recorded, want string }{
		{"nothing recorded", "", "disc_image"},
		{"a release only", "-", "disc_image"},
		{"BR-DISK", "BR-DISK", "disc_image"},
		{"Bluray", "Bluray-1080p", "disc_image"},
		{"DVD", "DVD", "dvd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, id, dir := imageMovie(t, "Film.iso")
			ctx := context.Background()
			if c.recorded != "" {
				q := map[string]string{"Film.iso": c.recorded}
				if c.recorded == "-" {
					q = nil
				}
				if _, err := svc.SetRecordedFiles(ctx, id, q, map[string]OldRelease{"Film.iso": {Group: "GRP"}}, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if f := linkedFile(t, s, id); f == nil || f.Quality.Source != c.want {
				t.Fatalf("recorded: %+v", f)
			}
			p := filepath.Join(dir, "Film.iso")
			writeFile(t, p, "the same disc, written again and longer")
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(p, later, later); err != nil {
				t.Fatal(err)
			}
			rescanAll(t, svc)
			if f := linkedFile(t, s, id); f == nil || f.Quality.Source != c.want || f.Size != 39 {
				t.Fatalf("written again: %+v", f)
			}
		})
	}
}

// With several images nobody can tell which one is the movie: none is
// linked, each is listed with the reason, and one can be picked by hand.
func TestSeveralDiscImagesAreListed(t *testing.T) {
	svc, s, id, _ := imageMovie(t, "Film A.iso", "Film B.iso")
	ctx := context.Background()
	if f := linkedFile(t, s, id); f != nil {
		t.Fatalf("linked %s", f.RelativePath)
	}
	ls, err := svc.Leftovers(ctx, id)
	if err != nil || len(ls) != 2 {
		t.Fatalf("leftovers %+v %v", ls, err)
	}
	for _, l := range ls {
		if l.Reason != "movie_more_than_one" {
			t.Fatalf("reason %+v", l)
		}
	}
	var ti mediafiles.Title
	if err := database.Get(ctx, s.Read(), "titles", id, &ti); err != nil {
		t.Fatal(err)
	}
	var f mediafiles.File
	if err := database.Get(ctx, s.Read(), "files", ls[0].FileID, &f); err != nil {
		t.Fatal(err)
	}
	if why := svc.matchMovie(ctx, ti, f, false, domain.System); why != "" {
		t.Fatalf("picked by hand: %s", why)
	}
	if got := linkedFile(t, s, id); got == nil || got.ID != f.ID {
		t.Fatalf("picked %+v", got)
	}
}

// Look only switched off and Keep up to date on: an image of unknown
// quality is not taken for a bad copy, so nothing is fetched to replace it.
func TestDiscImageIsNotSoughtAgain(t *testing.T) {
	svc, s, id, _ := imageMovie(t, "Film.iso")
	ctx := context.Background()
	_, lf := folderOfMovie(t, s, id)
	setLookOnly(t, s, lf.ID, false)
	keep := true
	if _, err := svc.Edit(ctx, id, TitleChange{KeepUpToDate: &keep}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET keep_up_to_date = 1 WHERE title_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRecordedFiles(ctx, id, nil, map[string]OldRelease{"Film.iso": {Group: "GRP"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := slotsOf(t, s, id)[0]; sl.State != mediafiles.SlotInLibrary || !sl.GoodEnough {
		t.Fatalf("a better copy is sought: %+v", sl)
	}
}

// The scan for new folders offers a movie that is only an image, and
// adopting it brings the image along.
func TestScanOffersADiscImage(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.iso"), "disc")
	writeFile(t, filepath.Join(lf.Path, "Empty Movie (2001)", "A.iso"), "one")
	writeFile(t, filepath.Join(lf.Path, "Empty Movie (2001)", "B.iso"), "two")
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	status := func(folder string) AdoptCandidate {
		t.Helper()
		p, err := PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		return byFolder(p)[folder]
	}
	if c := status("Heat (1995)"); c.Status != "no_video" {
		t.Fatalf("writable: %+v", c)
	}
	setLookOnly(t, s, lf.ID, true)
	if c := status("Heat (1995)"); c.Status != "matched" || c.Main != "Heat (1995)/Heat.iso" {
		t.Fatalf("look only: %+v", c)
	}
	if c := status("Empty Movie (2001)"); c.Status != "no_video" {
		t.Fatalf("two images: %+v", c)
	}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if res[0].Error != "" {
		t.Fatalf("adopt %+v", res)
	}
	if f := linkedFile(t, s, res[0].TitleID); f == nil || path.Base(f.RelativePath) != "Heat.iso" {
		t.Fatalf("adopted %+v", f)
	}
}

// Every image renamed at once is a rename, not a drive that went away.
func TestDiscImagesRenamedAtOnce(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	setLookOnly(t, s, lf.ID, true)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	movies := map[string]string{"Heat (1995)": "949", "Empty Movie (2001)": "5001"}
	ids := map[string]int64{}
	for folder, tmdb := range movies {
		writeFile(t, filepath.Join(lf.Path, folder, "Old.iso"), "disc")
		res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: folder, TMDB: tmdb}}, domain.System)
		if res[0].Error != "" {
			t.Fatalf("adopt %+v", res)
		}
		ids[folder] = res[0].TitleID
	}
	for folder := range movies {
		if err := os.Rename(filepath.Join(lf.Path, folder, "Old.iso"), filepath.Join(lf.Path, folder, "New.iso")); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.Rescan(ctx, domain.System)
	if err != nil || res.Unreachable != 0 || res.Missing != 2 {
		t.Fatalf("rescan %+v %v", res, err)
	}
	for folder, id := range ids {
		if f := linkedFile(t, s, id); f == nil || path.Base(f.RelativePath) != "New.iso" || f.State != "present" {
			t.Fatalf("%s: %+v", folder, f)
		}
	}
}

// A drive that went away with the videos is still noticed when an image that
// was always beside them is on another disk: nothing is marked missing.
func TestVideosGoneBesideADiscImage(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	setLookOnly(t, s, lf.ID, true)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	ids := []int64{}
	for folder, tmdb := range map[string]string{"Heat (1995)": "949", "Empty Movie (2001)": "5001"} {
		writeFile(t, filepath.Join(lf.Path, folder, "Film.mkv"), "video")
		writeFile(t, filepath.Join(lf.Path, folder, "Film.iso"), "disc")
		res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: folder, TMDB: tmdb}}, domain.System)
		if res[0].Error != "" {
			t.Fatalf("adopt %+v", res)
		}
		ids = append(ids, res[0].TitleID)
		if err := os.Remove(filepath.Join(lf.Path, folder, "Film.mkv")); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.Rescan(ctx, domain.System)
	if err != nil || res.Unreachable != 1 || res.Missing != 0 {
		t.Fatalf("rescan %+v %v", res, err)
	}
	for _, id := range ids {
		if f := linkedFile(t, s, id); f == nil || path.Base(f.RelativePath) != "Film.mkv" || f.State != "present" {
			t.Fatalf("copy %+v", f)
		}
	}
}

// A second folder of a movie that holds only an image is listed as another
// copy, as the scan says.
func TestSecondFolderWithADiscImage(t *testing.T) {
	_, s, id, _ := imageMovie(t, "Film.iso")
	ctx := context.Background()
	v, lf := folderOfMovie(t, s, id)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	writeFile(t, filepath.Join(lf.Path, "Second folder", "Film.iso"), "disc")
	if n, err := svc.recordExtraCopies(ctx, lf, v, "Second folder", domain.System); err != nil || n != 1 {
		t.Fatalf("recorded %d %v", n, err)
	}
}
