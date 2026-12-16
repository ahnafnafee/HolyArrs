package shows

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Switching a season, an episode or a copy's own choice re-checks the file
// at once: a kept episode below good enough asks for a better copy, and one
// switched off stops asking, with no save of the show in between.
func TestKeepSwitchesRecheckBetterCopy(t *testing.T) {
	svc, s, id, _, _, tick := tickShow(t)
	ctx := context.Background()
	ep := episodes(t, s, id)["S01E01"]
	var slotID, versionID int64
	if err := s.Read().QueryRow("SELECT id, version_id FROM slots WHERE item_id = ?", ep.ItemID).Scan(&slotID, &versionID); err != nil {
		t.Fatal(err)
	}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		name := "Lab.Show.S01E01.480p.HDTV.x264-GRP"
		f := &mediafiles.File{SlotIDs: []int64{slotID}, VersionID: versionID, RelativePath: "Lab Show/Season 01/a.mkv", Size: 1, Languages: []string{},
			MediaInfo: map[string]any{}, ReleaseName: &name, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ?, good_enough = 0 WHERE id = ?", f.ID, slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := func(step string, st mediafiles.SlotState) {
		t.Helper()
		var got mediafiles.SlotState
		if err := s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", slotID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != st {
			t.Fatalf("%s: state %s, want %s", step, got, st)
		}
	}
	if err := svc.TickSeason(ctx, id, 1, true, domain.System); err != nil {
		t.Fatal(err)
	}
	want("season ticked on", mediafiles.SlotBetterWanted)
	tick("S01E01", false)
	want("episode ticked off", mediafiles.SlotInLibrary)
	yes := true
	if _, _, _, err := svc.SetEpisodeInVersion(ctx, ep.ItemID, versionID, &yes, domain.System); err != nil {
		t.Fatal(err)
	}
	want("wanted in this copy", mediafiles.SlotBetterWanted)
	if _, _, _, err := svc.SetEpisodeInVersion(ctx, ep.ItemID, versionID, nil, domain.System); err != nil {
		t.Fatal(err)
	}
	want("copy follows the episode again", mediafiles.SlotInLibrary)
	if err := svc.SetSeason(ctx, id, 1, true, domain.System); err != nil {
		t.Fatal(err)
	}
	want("season set on", mediafiles.SlotBetterWanted)
	if err := svc.SetSeason(ctx, id, 1, false, domain.System); err != nil {
		t.Fatal(err)
	}
	want("season set off", mediafiles.SlotInLibrary)
}
