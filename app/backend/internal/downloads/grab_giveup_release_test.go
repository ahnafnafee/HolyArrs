package downloads

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A grab that gives up without turning the Release down leaves it passed over,
// not chosen, so it does not read as sent. It stays chosen while another Slot
// still holds it or a Download came of it.
func TestGiveUpPassesOverTheReleaseNoOneHolds(t *testing.T) {
	cases := []struct {
		name     string
		before   string // the Release's state when the grab gives up, if not chosen
		sibling  bool
		download bool
		turnDown bool
		want     string
	}{
		{"nothing else holds it", "", false, false, false, "passed_over"},
		{"a sibling Slot still waits on a send", "", true, false, false, "chosen"},
		{"a Download came of it", "", false, true, false, "chosen"},
		{"turned down stays turned down", "", false, false, true, "turned_down"},
		{"turned down by hand meanwhile", "turned_down", false, false, false, "turned_down"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := setup(t)
			ctx := context.Background()
			if c.before != "" {
				w.exec(t, "UPDATE releases SET state = ? WHERE id = ?", c.before, w.relID)
			}
			if c.sibling {
				// the sibling's own grab job is still queued, so it is not freed
				sib := addSibling(t, w, w.relID)
				if err := w.s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec(`INSERT INTO jobs(kind, state, subject, params, run_after, asked_by, created_at, created_by, updated_at, updated_by)
						VALUES('grab', 'queued', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), 'a', 'system', 'a', 'system', 'b', 'system')`, sib, w.relID)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if c.download {
				if err := w.s.Write(ctx, func(tx *sql.Tx) error {
					var dr int64
					if err := tx.QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&dr); err != nil {
						return err
					}
					_, err := tx.Exec(`INSERT INTO downloads(downloader_id, external_id, release_id, slot_ids, state, started_by, created_at, created_by, updated_at, updated_by)
						VALUES(?, 'h', ?, '[]', 'downloading', 'system', 'a', 'system', 'b', 'system')`, dr, w.relID)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			m.giveUp(ctx, w.slotID, w.relID, "the reply was not a torrent", c.turnDown, domain.System)
			if got := w.release(t).State; got != c.want {
				t.Fatalf("release %s, want %s", got, c.want)
			}
		})
	}
}

// A pack gives up for every Slot chosen for it, and the Release is passed over
// once the last of them is freed.
func TestGiveUpPassesOverThePackReleaseWithTheLastSlot(t *testing.T) {
	w, m := setup(t)
	addSibling(t, w, w.relID)
	m.giveUp(context.Background(), w.slotID, w.relID, "the reply was not a torrent", false, domain.System)
	if got := w.release(t).State; got != "passed_over" {
		t.Fatalf("release %s, want passed_over", got)
	}
}
