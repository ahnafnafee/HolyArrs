package shows

import (
	"context"
	"database/sql"
	"testing"
)

// "Get all missing" on a show whose only gap is an episode deleted by hand
// searches its season; the search HolyArrs runs on its own does not, and
// neither takes a protected or an unkept one.
func TestShowSeasonsByHandTakesGoneFiles(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	id := adoptCopper(t, svc, tmdb, addShowFolder(t, s))
	ep := episodes(t, s, id)["S01E02"]
	set := func(q string, arg int64) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, arg); return err }); err != nil {
			t.Fatal(err)
		}
	}
	// Season 1 is all there but for the episode deleted by hand.
	set("UPDATE slots SET state = 'in_library' WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)", id)
	set("UPDATE items SET keep_up_to_date = 1 WHERE title_id = ?", id)
	set("UPDATE parts SET keep_up_to_date = 1 WHERE title_id = ?", id)
	set("UPDATE versions SET keep_up_to_date = 1 WHERE title_id = ?", id)
	set("UPDATE titles SET keep_up_to_date = 1 WHERE id = ?", id)
	count := func() (byHand, own int) {
		t.Helper()
		a, err := ShowSeasonsByHand(ctx, s.Read(), id)
		if err != nil {
			t.Fatal(err)
		}
		b, err := ShowSeasonsToSearch(ctx, s.Read(), id)
		if err != nil {
			t.Fatal(err)
		}
		return len(a), len(b)
	}
	if a, b := count(); a != 0 || b != 0 {
		t.Fatalf("nothing gone: %d %d", a, b)
	}
	set("UPDATE files SET state = 'missing' WHERE id = (SELECT file_id FROM slots WHERE id = ?)", ep.SlotID)
	if a, b := count(); a != 1 || b != 0 {
		t.Fatalf("one gone: by hand %d, own %d; want 1 and 0", a, b)
	}
	set("UPDATE files SET protected = 1 WHERE id = (SELECT file_id FROM slots WHERE id = ?)", ep.SlotID)
	if a, _ := count(); a != 0 {
		t.Fatalf("protected: %d", a)
	}
	set("UPDATE files SET protected = 0 WHERE id = (SELECT file_id FROM slots WHERE id = ?)", ep.SlotID)
	set("UPDATE items SET keep_up_to_date = 0 WHERE id = ?", ep.ItemID)
	if a, _ := count(); a != 0 {
		t.Fatalf("not kept: %d", a)
	}
}
