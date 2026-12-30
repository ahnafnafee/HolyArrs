package shows

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// remake is another show of the same name: no specials, three episodes in
// season 1, and season 2 with one episode.
func remake() metadata.Show {
	return metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 1990, Status: "ended", IDs: map[string]string{"tmdb": "500"},
		Seasons: []metadata.Season{{Number: 1}, {Number: 2, Name: "The Second"}, {Number: 3}},
		Episodes: []metadata.Episode{
			{Season: 1, Number: 1, Name: "First", AirDate: tm("1990-01-06T02:00:00Z"), AirDay: "1990-01-05", ID: "r-101"},
			{Season: 1, Number: 2, Name: "Other", AirDate: tm("1990-01-13T02:00:00Z"), AirDay: "1990-01-12", ID: "r-102"},
			{Season: 1, Number: 3, Name: "Third", AirDate: tm("1990-01-20T02:00:00Z"), AirDay: "1990-01-19", ID: "r-103"},
			{Season: 2, Number: 1, Name: "Back", AirDate: tm("1991-01-20T02:00:00Z"), AirDay: "1991-01-19", ID: "r-201"},
			{Season: 3, Number: 1, Name: "Last", AirDate: tm("1992-01-20T02:00:00Z"), AirDay: "1992-01-19", ID: "r-301"},
		}}
}

func TestChangeShowMatch(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	// The first show has no season 3; the right one does.
	third := filepath.ToSlash(filepath.Join("Lab Show (2025)", "Season 3", "Lab.Show.S03E01.mkv"))
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(third)), "third season")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	id := res[0].TitleID
	tmdb.set(remake(), "tmdb:500")
	files := func(ep string) (fid int64) {
		t.Helper()
		_ = s.Read().QueryRow("SELECT COALESCE(file_id, 0) FROM slots WHERE id = ?", episodes(t, s, id)[ep].SlotID).Scan(&fid)
		return fid
	}
	e1, e2, double := files("S01E01"), files("S01E02"), files("S02E01")
	if e1 == 0 || e2 == 0 || double == 0 || double != files("S02E02") {
		t.Fatalf("before: %d %d %d %d", e1, e2, double, files("S02E02"))
	}
	if err := svc.Service.ChangeMatch(ctx, id, "tmdb:500", domain.System); err != nil {
		t.Fatal(err)
	}
	var year int
	var ids, status string
	if err := s.Read().QueryRow("SELECT year, source_ids, status FROM titles WHERE id = ?", id).Scan(&year, &ids, &status); err != nil || year != 1990 || ids != `{"tmdb":"500"}` || status != "ended" {
		t.Fatalf("title %d %s %s %v", year, ids, status, err)
	}
	eps := episodes(t, s, id)
	if files("S01E01") != e1 || files("S01E02") != e2 || files("S02E01") != double {
		t.Fatalf("files did not stay on their numbers: %+v", eps)
	}
	if e := eps["S01E02"]; e.Name != "Other" || e.IDs["tmdb"] != "r-102" || len(e.IDs) != 1 {
		t.Fatalf("S01E02 still the old show's: %+v", e)
	}
	if e := eps["S01E03"]; e.SlotID == 0 || !e.Keep {
		t.Fatalf("new episode %+v", e)
	}
	if e := eps["S02E02"]; !e.Dropped {
		t.Fatalf("S02E02 is not in the new show, its file stays as a leftover: %+v", e)
	}
	for _, gone := range []string{"S00E01", "S02E03"} {
		if _, ok := eps[gone]; ok {
			t.Errorf("%s of the old show stayed with no file", gone)
		}
	}
	// The queued rescan places the file the first show had no episode for.
	if countJobs(t, s, library.KindRescanTitle) != 1 {
		t.Fatal("no rescan queued")
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	if files("S03E01") == 0 {
		t.Fatal("the season 3 file was not placed on the new show")
	}

	// Refused: the same show by another of its ids, and one already here.
	if err := svc.Service.ChangeMatch(ctx, id, "tmdb:500", domain.System); !errors.Is(err, library.ErrSameMatch) {
		t.Fatalf("same show: %v", err)
	}
	other, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{LibraryFolderID: lf.ID}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var dup *ShowAlreadyAddedError
	if err := svc.Service.ChangeMatch(ctx, id, "tvdb:200", domain.System); !errors.As(err, &dup) || dup.TitleID != other {
		t.Fatalf("show already in the Library: %v", err)
	}
}

// Files named only by air day or running number got their episode from the
// old show, so they are placed again by the new show's own days.
func TestChangeShowMatchPlacesDailyFilesAgain(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.2025.01.12.720p.mkv"), "the twelfth")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 1 {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	id := res[0].TitleID
	setRow := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	setRow("UPDATE files SET release_name = 'Lab.Show.2025.01.12.720p.HDTV.x264-GRP'")
	var was int64
	if err := s.Read().QueryRow("SELECT id FROM files").Scan(&was); err != nil {
		t.Fatal(err)
	}
	sh := remake()
	sh.Episodes[2].AirDate, sh.Episodes[2].AirDay = tm("2025-01-12T12:00:00Z"), "2025-01-12"
	tmdb.set(sh, "tmdb:500")
	if err := svc.Service.ChangeMatch(ctx, id, "tmdb:500", domain.System); err != nil {
		t.Fatal(err)
	}
	// Placed at once, and still the same file with what was known of it.
	var number int
	var fid int64
	var release string
	if err := s.Read().QueryRow(`SELECT json_extract(i.numbers, '$.episode'), f.id, f.release_name FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id`).Scan(&number, &fid, &release); err != nil ||
		number != 3 || fid != was || release != "Lab.Show.2025.01.12.720p.HDTV.x264-GRP" {
		t.Fatalf("placed on episode %d as file %d (%s) %v, want 3 (aired that day) as file %d", number, fid, release, err, was)
	}

	// Deleted from disk: its episode is not looked for again.
	setRow("UPDATE files SET state = 'missing'")
	if err := svc.Service.ChangeMatch(ctx, id, "tmdb:100", domain.System); err != nil {
		t.Fatal(err)
	}
	if e := episodes(t, s, id)["S01E03"]; !e.Dropped || e.State == mediafiles.SlotWanted {
		t.Fatalf("the deleted file let go of its episode: %+v", e)
	}
}

// A file the wrong show placed by its release numbers goes by its own name
// in the right one.
func TestChangeShowMatchLetsReleaseNumbersGo(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	sh := labShow("tmdb", "100")
	sh.Episodes[2].AltSeason, sh.Episodes[2].AltEpisode = 2, 1 // S01E02, named S02E01 by releases
	sh.Episodes = sh.Episodes[:3]
	tmdb.set(sh, "tmdb:100")
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Lab.Show.S02E01.720p.mkv"), "second")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || episodes(t, s, res[0].TitleID)["S01E02"].State == mediafiles.SlotWanted {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	tmdb.set(remake(), "tmdb:500")
	if err := svc.Service.ChangeMatch(ctx, res[0].TitleID, "tmdb:500", domain.System); err != nil {
		t.Fatal(err)
	}
	eps := episodes(t, s, res[0].TitleID)
	if eps["S01E02"].State != mediafiles.SlotWanted || eps["S02E01"].State == mediafiles.SlotWanted {
		t.Fatalf("S01E02 %s, S02E01 %s; want the file on S02E01", eps["S01E02"].State, eps["S02E01"].State)
	}
}

// Seasons that are kept stay kept, and a longer show brings no more of them
// than the title's own choice for new seasons allows.
func TestChangeShowMatchKeepsSeasonChoices(t *testing.T) {
	for _, c := range []struct {
		name, seasonChoice, newParts string
		third                        bool
	}{{"all", "all", "all", true}, {"future", "future", "all", false}, {"no new seasons", "all", "none", false}} {
		svc, s, tmdb, _ := addShowService(t)
		ctx := context.Background()
		lf := addShowFolder(t, s)
		id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{LibraryFolderID: lf.ID, Seasons: "all"}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET season_choice = ?, new_parts_policy = ?, future_from = CASE WHEN ?1 = 'future' THEN '2026-10-13T12:00:00.000000000Z' END", c.seasonChoice, c.newParts)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		tmdb.set(remake(), "tmdb:500")
		if err := svc.Service.ChangeMatch(ctx, id, "tmdb:500", domain.System); err != nil {
			t.Fatal(err)
		}
		var first bool
		if err := s.Read().QueryRow("SELECT keep_up_to_date FROM parts WHERE title_id = ? AND number = 1", id).Scan(&first); err != nil || !first {
			t.Errorf("%s: season 1 is not kept any more (%v)", c.name, err)
		}
		var wanted int
		if err := s.Read().QueryRow(`SELECT count(*) FROM items i JOIN parts p ON p.id = i.part_id WHERE p.title_id = ? AND p.number = 3 AND p.keep_up_to_date = 1 AND i.keep_up_to_date = 1`, id).Scan(&wanted); err != nil || (wanted > 0) != c.third {
			t.Errorf("%s: season 3 has %d wanted episodes, %v", c.name, wanted, err)
		}
	}
}
