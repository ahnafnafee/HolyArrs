package downloads

import (
	"context"
	"fmt"
	"testing"
)

// reviewDownload is a finished download whose one Slot waits in Review, with
// or without a File already in the Library (#1070).
func reviewDownload(t *testing.T, file string, goodEnough int) (*world, *Manager, int64, int64) {
	t.Helper()
	w, m, id, _ := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	sid := w.download(t, id).SlotIDs[0]
	qs := []string{fmt.Sprintf(`UPDATE slots SET state = 'needs_a_decision', active_download_id = %d, good_enough = %d,
		last_reason = 'No file in the download matched an episode' WHERE id = %d`, id, goodEnough, sid)}
	if file != "" {
		qs = append(qs, fmt.Sprintf(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state)
			SELECT '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', version_id, 'a.mkv', '2026-01-01T00:00:00Z', 'imported', 'move', '%s' FROM slots WHERE id = %d`, file, sid),
			fmt.Sprintf(`UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = %d`, sid))
	}
	for _, q := range qs {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	return w, m, id, sid
}

func slotTie(t *testing.T, w *world, sid int64) bool {
	t.Helper()
	var n int
	if err := w.s.Read().QueryRow("SELECT active_download_id IS NOT NULL FROM slots WHERE id = ?", sid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// Removing a download takes its Review rows with it: back to In library with
// a good-enough File, still looking for better below that, Wanted without one.
func TestRemoveLetsReviewRowsGo(t *testing.T) {
	for _, c := range []struct {
		file string
		good int
		want string
	}{
		{"", 0, "wanted"},
		{"present", 1, "in_library"},
		{"present", 0, "better_wanted"},
		{"missing", 1, "wanted"},
	} {
		w, m, id, sid := reviewDownload(t, c.file, c.good)
		if _, err := m.RemoveSaid(context.Background(), id, RemoveChoice{}, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		if got := slotState(t, w, sid); got != c.want || slotTie(t, w, sid) {
			t.Fatalf("file %q good %d: %s tied=%v, want %s", c.file, c.good, got, slotTie(t, w, sid), c.want)
		}
	}
}

// Remove with Search again searches for a Review row that has no good File;
// one already in the Library is left alone.
func TestRemoveSearchAgainSearchesReviewRow(t *testing.T) {
	for _, c := range []struct {
		file   string
		good   int
		search bool
	}{{"", 0, true}, {"present", 1, false}} {
		w, m, id, sid := reviewDownload(t, c.file, c.good)
		var searched []int64
		m.OnFailed = func(_ context.Context, s int64) { searched = append(searched, s) }
		if _, err := m.RemoveSaid(context.Background(), id, RemoveChoice{TurnDown: true, SearchAgain: true}, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		if got := len(searched) == 1 && searched[0] == sid; got != c.search {
			t.Fatalf("file %q: searched %v", c.file, searched)
		}
		if slotState(t, w, sid) == "needs_a_decision" {
			t.Fatal("still in Review")
		}
	}
}

// Rows already stuck on a removed download (before the fix) go on the next
// sync; a Review row on a live download stays.
func TestSyncFreesStuckReviewRows(t *testing.T) {
	w, m, id, sid := reviewDownload(t, "present", 1)
	m.releaseStuckDecisions(context.Background())
	if slotState(t, w, sid) != "needs_a_decision" {
		t.Fatal("a live download's Review row moved")
	}
	if err := execSQL(w, fmt.Sprintf("UPDATE downloads SET state = 'cleaned' WHERE id = %d", id)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := slotState(t, w, sid); got != "in_library" || slotTie(t, w, sid) {
		t.Fatalf("stuck row: %s", got)
	}
}
