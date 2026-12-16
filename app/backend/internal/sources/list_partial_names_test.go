package sources

import (
	"context"
	"database/sql"
	"testing"
)

// A Release turned down for some Slots only keeps no Title in List, whatever
// else is on the page, so the old-app blocklist treats it the same every time.
func TestListPartialTurnDownKeepsNoTitle(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/feed")
	ctx := context.Background()
	err := f.s.Write(ctx, func(tx *sql.Tx) error {
		for _, r := range []struct{ name, state, verdict, at string }{
			{"Whole", "turned_down", `{}`, "2026-12-01T00:00:01Z"},
			{"Partial", "refused", `{"turned_down_slot_ids":[` + itoa(f.slotID) + `]}`, "2026-12-01T00:00:02Z"},
		} {
			if _, err := tx.Exec(`INSERT INTO releases(created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, size,
				flags, parsed, matched_slot_ids, verdict, found_by, state) SELECT ?, created_by, ?, created_by, ?, ?, 'magnet:?x', 'torrent', 1,
				'[]', '{}', ?, ?, 'hand_search', ? FROM sources WHERE id = ?`,
				r.at, r.at, f.srcID, r.name, "["+itoa(f.slotID)+"]", r.verdict, r.state, f.srcID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	list, total, err := (&Searcher{Store: f.s}).List(ctx, "turned_down", 50, 0)
	if err != nil || total != 2 {
		t.Fatalf("total %d err %v", total, err)
	}
	for _, x := range list {
		want := x.Name == "Whole"
		if (x.TitleID != 0) != want || x.SourceName != "Test" {
			t.Fatalf("%s: TitleID %d SourceName %q", x.Name, x.TitleID, x.SourceName)
		}
	}
}
