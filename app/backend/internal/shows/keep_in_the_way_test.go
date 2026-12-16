package shows

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Keep the one there (#1236): an episode waiting on a decision because a
// file HolyArrs did not place sits where it goes is linked to that file by
// a rescan of the show, and nothing on disk changes.
func TestRescanTitleLinksTheFileInTheWay(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id := adoptCopper(t, svc, tmdb, lf)
	before := snapshot(t, lf.Path)
	eps := episodes(t, s, id)
	ep := eps["S01E05"]
	var fileID int64
	_ = s.Read().QueryRow("SELECT file_id FROM slots WHERE item_id = ?", ep.ItemID).Scan(&fileID)
	if err := s.Write(ctx, execTx("DELETE FROM files WHERE id = ?", fileID)); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, execTx("UPDATE slots SET file_id = NULL, state = 'needs_a_decision', last_reason = ? WHERE item_id = ?",
		"a file with the same name that HolyArrs did not place is already in the folder; move it out of the folder, then import again", ep.ItemID)); err != nil {
		t.Fatal(err)
	}
	if f := filled(t, s, id); f["S01E05"] {
		t.Fatal("still linked before the rescan")
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	if f := filled(t, s, id); !f["S01E05"] {
		t.Fatalf("the file in the way was not linked: %v", f)
	}
	var state string
	_ = s.Read().QueryRow("SELECT state FROM slots WHERE item_id = ?", ep.ItemID).Scan(&state)
	if state == "needs_a_decision" {
		t.Fatal("the episode still waits on a decision")
	}
	if after := snapshot(t, lf.Path); len(after) != len(before) {
		t.Fatalf("the disk changed: %d -> %d", len(before), len(after))
	}
}
