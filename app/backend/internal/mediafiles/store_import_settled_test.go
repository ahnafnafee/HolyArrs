package mediafiles

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestCleanupWaiting(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	ctx := context.Background()

	empty, err := CleanupWaiting(ctx, s.Read(), nil)
	if err != nil {
		t.Fatalf("empty input: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty input: got %v, want empty map", empty)
	}

	var dl1, dl2, dl3 int64
	var slotWanted, slotUnmonitored, slotFailedUnmonitored, slotDone int64
	err = s.Write(ctx, func(tx *sql.Tx) error {
		ti := &Title{
			Kind: "show", GateDriver: "none", Name: "Example", SortName: "example",
			Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "tmdb",
			NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{},
			WhyAdded: "by_hand", Artwork: []string{}, Status: "running", State: "active", KeepUpToDate: true,
		}
		if _, err := database.Insert(tx, "titles", ti, domain.System); err != nil {
			return err
		}
		var pr int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&pr); err != nil {
			return err
		}
		lf := &LibraryFolder{Kind: "show", Path: t.TempDir(), Health: "ok"}
		if _, err := database.Insert(tx, "library_folders", lf, domain.System); err != nil {
			return err
		}
		v := &Version{TitleID: ti.ID, Label: "Main", PickRulesID: pr, LibraryFolderID: lf.ID, FolderName: "Example", IsMain: true, KeepUpToDate: true}
		if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
			return err
		}
		for i, keep := range []bool{true, false, false, true} {
			it := &Item{
				TitleID: ti.ID, Kind: "episode", Numbers: Numbers{Season: intPtr(1), Episode: intPtr(i + 1)},
				KeepUpToDate: keep, SourceIDs: map[string]string{},
			}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			sl := &Slot{ItemID: it.ID, VersionID: v.ID, State: SlotWanted}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
			switch i {
			case 0:
				slotWanted = sl.ID
			case 1:
				slotUnmonitored = sl.ID
			case 2:
				slotFailedUnmonitored = sl.ID
			case 3:
				slotDone = sl.ID
			}
		}

		const now = "2026-01-01T00:00:00Z"
		res, err := tx.Exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
			VALUES (?, 'system', ?, 'system', 'dl', 'qbittorrent', 'torrent', 'http://localhost:8080')`, now, now)
		if err != nil {
			return err
		}
		dlrID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		insertDL := func(ext string) (int64, error) {
			r, err := tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, started_by)
				VALUES (?, 'system', ?, 'system', ?, ?, 'system')`, now, now, dlrID, ext)
			if err != nil {
				return 0, err
			}
			return r.LastInsertId()
		}
		if dl1, err = insertDL("ext-1"); err != nil {
			return err
		}
		if dl2, err = insertDL("ext-2"); err != nil {
			return err
		}
		if dl3, err = insertDL("ext-3"); err != nil {
			return err
		}
		insertImp := func(dlID int64, state string) error {
			_, err := tx.Exec(`INSERT INTO imports (created_at, created_by, updated_at, updated_by, download_id, from_path, kind, mode, state)
				VALUES (?, 'system', ?, 'system', ?, '/tmp/x', 'show', 'auto', ?)`, now, now, dlID, state)
			return err
		}
		// dl1: older import failed, newest import partly_done -> only monitored wanted slot waits.
		if err := insertImp(dl1, "failed"); err != nil {
			return err
		}
		if err := insertImp(dl1, "partly_done"); err != nil {
			return err
		}
		// dl2: newest import failed -> unfilled slot waits even when unmonitored.
		if err := insertImp(dl2, "failed"); err != nil {
			return err
		}
		// dl3: newest import done -> omitted.
		return insertImp(dl3, "done")
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := CleanupWaiting(ctx, s.Read(), map[int64][]int64{
		dl1: {slotWanted, slotUnmonitored},
		dl2: {slotFailedUnmonitored},
		dl3: {slotDone},
	})
	if err != nil {
		t.Fatalf("CleanupWaiting: %v", err)
	}
	if !slices.Equal(got[dl1], []int64{slotWanted}) {
		t.Errorf("dl1 (partly_done) = %v, want [%d]", got[dl1], slotWanted)
	}
	if !slices.Equal(got[dl2], []int64{slotFailedUnmonitored}) {
		t.Errorf("dl2 (failed) = %v, want [%d]", got[dl2], slotFailedUnmonitored)
	}
	if _, ok := got[dl3]; ok {
		t.Errorf("dl3 (done) should be omitted, got %v", got[dl3])
	}

	// One read finds which downloads still wait, then one read per waiting
	// download: the finished one (dl3) costs nothing.
	c := countingReads(t, s)
	n := c.reads(func() {
		if _, err := CleanupWaiting(ctx, c.db, map[int64][]int64{dl1: {slotWanted, slotUnmonitored}, dl2: {slotFailedUnmonitored}, dl3: {slotDone}}); err != nil {
			t.Fatal(err)
		}
	})
	if n != 3 {
		t.Errorf("CleanupWaiting ran %d reads for 3 downloads (2 waiting); want 3", n)
	}
}

func intPtr(v int) *int { return &v }
