package mediaservers

import (
	"context"
	"database/sql"
	"testing"
)

// WatchedWhen gives each title's latest play for the person's own accounts
// only, says whether they are linked, and answers nothing with history off.
func TestWatchedWhen(t *testing.T) {
	w, movie, show := mineWorld(t)
	seen(t, w, "Plex", "22", "ana", show, 1, 1)
	seen(t, w, "Plex", "22", "ana", movie, 0, 0)
	seen(t, w, "Plex", "33", "kid", show, 3, 1)
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE watch_state SET last_watched_at = '2026-05-02T20:00:00Z' WHERE account_key = '22' AND title_id = ?`, show)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	got, linked, err := WatchedWhen(context.Background(), w.s.Read(), 7)
	if err != nil || !linked {
		t.Fatalf("ana linked=%v err=%v", linked, err)
	}
	if len(got) != 2 || got[show].Format("2006-01-02") != "2026-05-02" || !got[movie].IsZero() {
		t.Fatalf("ana %v", got)
	}
	// Bo has no link; Rae R is linked and watched nothing.
	if got, linked, _ := WatchedWhen(context.Background(), w.s.Read(), 9); linked || len(got) != 0 {
		t.Fatalf("bo %v %v", got, linked)
	}
	if got, linked, _ := WatchedWhen(context.Background(), w.s.Read(), 8); !linked || len(got) != 0 {
		t.Fatalf("rae %v %v", got, linked)
	}
	watchOn(t, w, false)
	if got, linked, _ := WatchedWhen(context.Background(), w.s.Read(), 7); linked || len(got) != 0 {
		t.Fatalf("history off: %v %v", got, linked)
	}
}
