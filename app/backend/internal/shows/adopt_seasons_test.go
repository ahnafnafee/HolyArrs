package shows

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A show folder adopted with a season choice is added with it: with
// future, the past episodes it lacks are not kept up to date, so nothing
// searches for them; without one it takes the show settings' choice.
func TestAdoptShowWithASeasonChoice(t *testing.T) {
	for _, tc := range []struct {
		seasons string
		choice  string
		kept    bool
		have    bool // the aired episodes with a file are kept up to date
	}{
		{library.SeasonsFuture, library.SeasonsFuture, false, false},
		{library.SeasonsHave, library.SeasonsFuture, false, true},
		{"", library.SeasonsAll, true, true},
	} {
		t.Run("seasons="+tc.seasons, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			showTree(t, lf.Path)
			// S01E02 aired long ago and has no file here.
			for _, f := range []string{"Lab Show - S01E02 - Second.mkv", "S01E02.small.mkv"} {
				if err := os.Remove(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", f)); err != nil {
					t.Fatal(err)
				}
			}
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100", Seasons: tc.seasons}}, domain.System)
			if err != nil || len(res) != 1 || res[0].Error != "" {
				t.Fatalf("%+v %v", res, err)
			}
			id := res[0].TitleID
			var choice string
			if err := s.Read().QueryRow("SELECT season_choice FROM titles WHERE id = ?", id).Scan(&choice); err != nil || choice != tc.choice {
				t.Fatalf("season choice %q, want %q (%v)", choice, tc.choice, err)
			}
			// The aired episodes with no file, out of Specials: S01E02.
			var missing, kept int
			if err := s.Read().QueryRow(`SELECT count(*), COALESCE(sum(i.keep_up_to_date), 0) FROM items i JOIN slots sl ON sl.item_id = i.id JOIN parts p ON p.id = i.part_id AND p.number > 0
				WHERE i.title_id = ? AND i.kind = 'episode' AND sl.file_id IS NULL AND i.air_date IS NOT NULL AND i.air_date <= ?`,
				id, database.FormatTime(svc.Clock())).Scan(&missing, &kept); err != nil {
				t.Fatal(err)
			}
			if missing == 0 {
				t.Fatal("the lab show has no aired episode without a file")
			}
			if want := map[bool]int{true: missing, false: 0}[tc.kept]; kept != want {
				t.Fatalf("%d of %d missing aired episodes kept up to date, want %d", kept, missing, want)
			}
			var held, heldKept int
			if err := s.Read().QueryRow(`SELECT count(*), COALESCE(sum(i.keep_up_to_date), 0) FROM items i JOIN slots sl ON sl.item_id = i.id
				WHERE i.title_id = ? AND i.kind = 'episode' AND sl.file_id IS NOT NULL AND i.air_date IS NOT NULL AND i.air_date <= ?`, id, database.FormatTime(svc.Clock())).Scan(&held, &heldKept); err != nil || held == 0 {
				t.Fatalf("%d aired episodes with a file (%v)", held, err)
			}
			if want := map[bool]int{true: held, false: 0}[tc.have]; heldKept != want {
				t.Fatalf("%d of %d aired episodes with a file kept up to date, want %d", heldKept, held, want)
			}
			// Their seasons are kept up to date too, or nothing would search them.
			var seasonsOff int
			if err := s.Read().QueryRow(`SELECT count(DISTINCT p.id) FROM parts p JOIN items i ON i.part_id = p.id JOIN slots sl ON sl.item_id = i.id
				WHERE p.title_id = ? AND p.keep_up_to_date = 0 AND i.keep_up_to_date = 1 AND sl.file_id IS NOT NULL`, id).Scan(&seasonsOff); err != nil || seasonsOff != 0 {
				t.Fatalf("%d seasons off that hold kept episodes with files (%v)", seasonsOff, err)
			}
			// The adopted episodes keep their files either way.
			if eps := episodes(t, s, id); eps["S01E01"].SlotID == 0 || eps["S01E01"].State == "wanted" {
				t.Fatalf("S01E01 %+v", eps["S01E01"])
			}
		})
	}
}

// The old apps' season pass choice "existing" keeps exactly the episodes
// with a file and their seasons; missing episodes, coming ones, seasons
// without files and Specials are switched off. Twice changes nothing.
func TestKeepOnlyHave(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	for _, f := range []string{"Lab Show - S01E02 - Second.mkv", "S01E02.small.mkv"} {
		if err := os.Remove(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", f)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100", Seasons: library.SeasonsAll}}, domain.System)
	if err != nil || len(res) != 1 || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	id := res[0].TitleID
	for range 2 {
		if err := svc.KeepOnlyHave(ctx, id, domain.System); err != nil {
			t.Fatal(err)
		}
		var wrong int
		if err := s.Read().QueryRow(`SELECT count(*) FROM items i JOIN parts p ON p.id = i.part_id WHERE i.title_id = ? AND i.kind = 'episode'
			AND i.keep_up_to_date != (p.number > 0 AND EXISTS (SELECT 1 FROM slots sl WHERE sl.item_id = i.id AND sl.file_id IS NOT NULL))`, id).Scan(&wrong); err != nil || wrong != 0 {
			t.Fatalf("%d episodes with the wrong switch (%v)", wrong, err)
		}
		var seasons int
		if err := s.Read().QueryRow(`SELECT count(*) FROM parts p WHERE p.title_id = ? AND p.kind = 'season'
			AND p.keep_up_to_date != EXISTS (SELECT 1 FROM items i WHERE i.part_id = p.id AND i.keep_up_to_date = 1)`, id).Scan(&seasons); err != nil || seasons != 0 {
			t.Fatalf("%d seasons with the wrong switch (%v)", seasons, err)
		}
		var kept int
		if err := s.Read().QueryRow(`SELECT count(*) FROM items WHERE title_id = ? AND kind = 'episode' AND keep_up_to_date = 1`, id).Scan(&kept); err != nil || kept == 0 {
			t.Fatalf("%d kept (%v)", kept, err)
		}
	}
	if err := svc.KeepOnlyHave(ctx, 999999, domain.System); err == nil {
		t.Fatal("an unknown title was accepted")
	}
}
