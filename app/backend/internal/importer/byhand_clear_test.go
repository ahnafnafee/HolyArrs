package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The import leaves some files without marking them as waiting. Placing the
// extra video by hand asks for the clear only when none of those may be wanted.
func TestImportByHandCountsEveryFileOfTheDownload(t *testing.T) {
	const extra = "Copper.Valley.S01E05.1080p.WEB.H264-HOLYARRS.mkv"
	for name, c := range map[string]struct {
		more  string
		clear int
	}{
		"only the extra":           {"", 1},
		"a video with an odd name": {"copper-uncut-final.mkv", 0},
		"a sample":                 {"Sample/copper-sample.mkv", 1},
		"an episode not asked for": {ep(3), 1},
		"a file that is no video":  {"copper.nfo", 1},
		"a cover with an odd name": {"cover.jpg", 1},
	} {
		t.Run(name, func(t *testing.T) {
			files := []string{ep(1), ep(2), extra}
			if c.more != "" {
				files = append(files, c.more)
			}
			w := showSetup(t, []int{1, 2}, files...)
			calls := 0
			im := &Importer{Store: w.s, SavePath: w.dl, OnImported: func(context.Context, int64) { calls++ }}
			if imp, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "partly_done" || calls != 0 {
				t.Fatalf("import %+v err %v, asked %d times", imp, err, calls)
			}
			// A page closed right after the files are placed changes nothing.
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			im.OnImported = func(ctx context.Context, _ int64) {
				stop()
				if ctx.Err() != nil {
					t.Error("the clear ends with the page")
				}
				calls++
			}
			rs, err := im.ImportByHand(ctx, []ByHandItem{{Path: filepath.Join(w.dl, packName, extra), SlotID: w.slots[3]}}, domain.System)
			if err != nil || rs[0].Outcome != "placed" {
				t.Fatalf("by hand %+v %v", rs, err)
			}
			if calls != c.clear {
				t.Fatalf("asked for the clear %d times, want %d", calls, c.clear)
			}
		})
	}
}

// A movie job may hold a second film. One film placed by hand keeps the job.
func TestImportByHandKeepsAJobWithASecondFilm(t *testing.T) {
	w := setup(t)
	first, second := filepath.Join(w.dl, "film-one.mkv"), filepath.Join(w.dl, "film-two.mkv")
	write(t, first, 2048)
	write(t, second, 2048)
	calls := 0
	im := &Importer{Store: w.s, SavePath: w.dl, OnImported: func(context.Context, int64) { calls++ }}
	leftByImport(t, w.s, w.dlID, w.slotID, first, second)
	rs, err := im.ImportByHand(context.Background(), []ByHandItem{{Path: first, SlotID: w.slotID}}, domain.System)
	if err != nil || rs[0].Outcome != "placed" || calls != 0 {
		t.Fatalf("%+v %v, asked for the clear %d times", rs, err, calls)
	}
	rs, err = im.ImportByHand(context.Background(), []ByHandItem{{Path: second, SlotID: w.slotID, Replace: true}}, domain.System)
	if err != nil || rs[0].Outcome != "placed" || calls != 1 {
		t.Fatalf("both placed: %+v %v, asked for the clear %d times", rs, err, calls)
	}
}

// leftByImport records an import that failed for these videos and left the
// Slot on a card.
func leftByImport(t *testing.T, s *database.Store, downloadID, slotID int64, paths ...string) {
	t.Helper()
	imp := &mediafiles.Import{DownloadID: &downloadID, Kind: "movie", Mode: "auto", State: "failed"}
	for _, p := range paths {
		imp.Plan = append(imp.Plan, mediafiles.PlanStep{SourceFile: p, TargetSlotIDs: []int64{}, Method: "refuse", Why: []string{"does not match the Title"}})
		imp.Result = append(imp.Result, mediafiles.PlaceResult{SourceFile: p, Outcome: "refused", PlacedBy: "none"})
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE slots SET state = 'needs_a_decision', active_download_id = ? WHERE id = ?", downloadID, slotID); err != nil {
			return err
		}
		_, err := database.Insert(tx, "imports", imp, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
