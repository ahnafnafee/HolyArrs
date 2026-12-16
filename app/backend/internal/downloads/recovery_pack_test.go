package downloads

// Gaps found in review: each Slot of a season pack, an old grab Job of another
// Release, and a lost send older than 14 days.

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// sibling adds a second Slot chosen for the same Release (a season pack: one grab Job, on the first Slot).
func sibling(t *testing.T, w *world, i int) (sid int64) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO versions(created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
			SELECT v.created_at, v.created_by, v.updated_at, v.updated_by, v.title_id, v.label || ?, v.pick_rules_id, v.library_folder_id, v.folder_name || ?, 0 FROM versions v JOIN slots s ON s.version_id = v.id WHERE s.id = ?`, i, i, w.slotID)
		if err != nil {
			return err
		}
		vid, _ := r.LastInsertId()
		s, err := tx.Exec(`INSERT INTO slots(created_at, created_by, updated_at, updated_by, item_id, version_id, state, chosen_release_id)
			SELECT created_at, created_by, updated_at, updated_by, item_id, ?, 'chosen', ? FROM slots WHERE id = ?`, vid, w.relID, w.slotID)
		if err != nil {
			return err
		}
		sid, _ = s.LastInsertId()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return sid
}

// Every Slot of a season pack lost the send, and the pass sends each again with
// the pack's own Release, never a Release of an older grab Job.
func TestRecoverySendsEveryPackSlotWithItsLostRelease(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	a, b := sibling(t, w, 1), sibling(t, w, 2)
	var got [][2]int64
	m.Resend = func(_ context.Context, s, r int64) error { got = append(got, [2]int64{s, r}); return nil }
	ctx := context.Background()
	// b's last grab Job is a month-old one for another Release.
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		var rel domain.Release
		if err := database.Get(ctx, tx, "releases", w.relID, &rel); err != nil {
			return err
		}
		rel.ID, rel.Name = 0, "Old.Release.From.Last.Month"
		if _, err := database.Insert(tx, "releases", &rel, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO jobs(kind, state, subject, params, attempt, max_attempts, run_after, asked_by, created_at, created_by, updated_at, updated_by)
			VALUES('grab', 'failed', json_object('type','slot','id',?), json_object('release_id',?), 5, 5, '2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system')`, b, rel.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	failSend(t, w, m)
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	want := [][2]int64{{w.slotID, w.relID}, {a, w.relID}, {b, w.relID}}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("sent again %v, want %v", got, want)
	}
}

// A send lost more than 14 days ago is left to the usual searches, also after a
// restart, which counts as a recovery.
func TestRecoveryLeavesOldLostSendsAlone(t *testing.T) {
	w, m, sent := recoveryWorld(t)
	failSend(t, w, m)
	recoverDownloader(t, w, m)
	w.advance(recoveryMaxAge + time.Hour)
	m.recovery, m.recoverySeen = nil, nil // a restart
	m.resendAfterRecovery(context.Background())
	if *sent != 0 || len(w.failedSlots) != 0 {
		t.Fatalf("an old lost send was acted on: sent %d, searched %v", *sent, w.failedSlots)
	}
}

// A season pack sent again once and lost once more is not sent a third time
// through one of its other Slots: they all pick again.
func TestRecoveryPackIsSentAgainOnlyOnce(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	ctx := context.Background()
	a := sibling(t, w, 1)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.pick_slot_ids', json_array(?, ?)) WHERE id = ?", w.slotID, a, w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sent := 0
	// As the Searcher does, sending the pack again chooses both Slots.
	m.Resend = func(ctx context.Context, slotID, releaseID int64) error {
		sent++
		return w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE slots SET state = 'chosen', chosen_release_id = ? WHERE id IN (?, ?) AND state = 'wanted'", releaseID, w.slotID, a)
			return err
		})
	}
	failSend(t, w, m)
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if sent != 1 {
		t.Fatalf("first pass sent the pack %d times", sent)
	}
	failSend(t, w, m)
	w.advance(recoveryWindow)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if sent != 1 || len(w.failedSlots) != 2 {
		t.Fatalf("after losing it again: sent %d, searched %v; want 1 and both Slots searched", sent, w.failedSlots)
	}
}

func TestNamesDownloaderWholeName(t *testing.T) {
	for _, c := range []struct {
		reason, name string
		want         bool
	}{
		{"not sent: no torrent Downloader can take it now: qBit is resting until 11:10 UTC after failing", "qBit", true},
		{"not sent: qBit 2: connection refused", "qBit", false},
		{"not sent: qBit 2: connection refused", "qBit 2", true},
		{"not sent: qBit2 is resting; qBit is resting", "qBit", true},
		{"not sent: something", "", false},
	} {
		if got := namesDownloader(c.reason, c.name); got != c.want {
			t.Errorf("%q in %q = %v", c.name, c.reason, got)
		}
	}
}
