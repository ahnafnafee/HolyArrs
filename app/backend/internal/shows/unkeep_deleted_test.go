package shows

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// With the switch on, an episode whose file is deleted from disk loses Keep
// up to date, as Sonarr's "unmonitor deleted episodes" does; the show and
// its other episodes keep theirs.
func TestRescanUnkeepsDeletedEpisode(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	id := res[0].TitleID
	if !episodes(t, s, id)["S01E01"].Keep || !episodes(t, s, id)["S01E02"].Keep {
		t.Fatal("episodes should start kept up to date")
	}
	rules := importer.DefaultFileRules()
	rules.UnkeepDeletedEpisodes = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.WEB-DL.H264-GRP.mkv")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("rescan %+v %v", r, err)
	}
	eps := episodes(t, s, id)
	if eps["S01E01"].Keep || !eps["S01E02"].Keep {
		t.Fatalf("S01E01 keep %v, S01E02 keep %v", eps["S01E01"].Keep, eps["S01E02"].Keep)
	}
	var show bool
	_ = s.Read().QueryRow("SELECT keep_up_to_date FROM titles WHERE id = ?", id).Scan(&show)
	if !show {
		t.Fatal("the show lost Keep up to date")
	}
	evs, _ := s.RecentEvents(ctx, 5)
	found := false
	for _, e := range evs {
		found = found || e.Kind == domain.EventSeasonChanged && e.Summary == "Lab Show S01E01: Keep up to date off, its file was deleted from disk"
	}
	if !found {
		t.Fatalf("no episode event: %+v", evs)
	}
}

// oneVersionEpisode adopts Lab Show and makes S01E01 wanted through its
// Slot's own choice only, as an episode asked for in one Version is, then
// saves the rules and deletes its file. It returns the episode's Slot.
func oneVersionEpisode(t *testing.T, rules importer.FileRules) (*sql.DB, int64) {
	t.Helper()
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	ep := episodes(t, s, res[0].TitleID)["S01E01"].ItemID
	var slot int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 0 WHERE id = ?", ep); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE slots SET keep_up_to_date = 1 WHERE item_id = ?", ep); err != nil {
			return err
		}
		return tx.QueryRow("SELECT id FROM slots WHERE item_id = ?", ep).Scan(&slot)
	}); err != nil {
		t.Fatal(err)
	}
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.WEB-DL.H264-GRP.mkv")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("rescan %+v %v", r, err)
	}
	return s.Read(), slot
}

// Stop looking also turns off a Slot's own choice: an episode wanted in one
// Version only stops being looked for like any other.
func TestRescanUnkeepsOneVersionEpisode(t *testing.T) {
	rules := importer.DefaultFileRules()
	rules.UnkeepDeletedEpisodes = true
	db, slot := oneVersionEpisode(t, rules)
	var keep sql.NullBool
	if err := db.QueryRow("SELECT keep_up_to_date FROM slots WHERE id = ?", slot).Scan(&keep); err != nil {
		t.Fatal(err)
	}
	if !keep.Valid || keep.Bool {
		t.Fatalf("the Slot's own choice is %+v, want off", keep)
	}
}

// Look again follows a Slot's own choice: an episode wanted in one Version
// only is wanted again.
func TestRescanLooksAgainForOneVersionEpisode(t *testing.T) {
	rules := importer.DefaultFileRules()
	rules.LookAgainDeletedEpisodes = true
	db, slot := oneVersionEpisode(t, rules)
	var state string
	var file sql.NullInt64
	if err := db.QueryRow("SELECT state, file_id FROM slots WHERE id = ?", slot).Scan(&state, &file); err != nil {
		t.Fatal(err)
	}
	if state != "wanted" || file.Valid {
		t.Fatalf("the episode is %s, file kept %v", state, file.Valid)
	}
}

// Issue 2709: an episode marked missing while deleted episodes were left as
// they are stays so on a rescan after the choice becomes look again. The disk
// check lists it and makes it, and only it, wanted again.
func TestCheckDiskLooksAgainForEarlierMissingEpisode(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	if err := os.Remove(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.WEB-DL.H264-GRP.mkv")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("rescan %+v %v", r, err)
	}
	rules := importer.DefaultFileRules()
	rules.LookAgainDeletedEpisodes = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	state := func(ep string) (state string, file sql.NullInt64) {
		t.Helper()
		if err := s.Read().QueryRow("SELECT state, file_id FROM slots WHERE item_id = ?", episodes(t, s, res[0].TitleID)[ep].ItemID).Scan(&state, &file); err != nil {
			t.Fatal(err)
		}
		return state, file
	}
	if st, file := state("S01E01"); st == "wanted" || !file.Valid {
		t.Fatalf("a rescan made S01E01 %s, file kept %v", st, file.Valid)
	}
	before, _ := state("S01E02")
	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil || r.StillN != 1 {
		t.Fatalf("report: %+v, %v", r, err)
	}
	if got, err := svc.FixDisk(ctx, lf.ID, library.DiskFix{LookAgain: []int64{r.Still[0].FileID}}, domain.System); err != nil || got.LookAgain != 1 {
		t.Fatalf("fix: %+v, %v", got, err)
	}
	if st, file := state("S01E01"); st != "wanted" || file.Valid {
		t.Fatalf("S01E01 is %s, file kept %v", st, file.Valid)
	}
	if st, file := state("S01E02"); st != before || !file.Valid {
		t.Fatalf("S01E02 went from %s to %s", before, st)
	}
}
