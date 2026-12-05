package downloads

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"testing"
)

// A failed download stays removable, so one the Downloader or another tool
// already dropped does not sit in Downloads for good. On a Downloader
// HolyArrs only reads, only HolyArrs' record goes and the client is not asked.
func TestRemoveClearsAFailedDownload(t *testing.T) {
	for _, writable := range []int{1, 0} {
		w, m := setup(t)
		id := grabbed(t, w, m)
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloads SET state = 'failed', state_reason = 'the Downloader says Too many parts missing' WHERE id = ?", id)
			if err == nil {
				_, err = tx.Exec("UPDATE downloaders SET writable = ?", writable)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		w.fake.mu.Lock()
		delete(w.fake.torrents, hash)
		w.fake.mu.Unlock()
		if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
			t.Fatalf("writable=%d remove failed: %v", writable, err)
		}
		if d := w.download(t, id); d.State != "cleaned" {
			t.Fatalf("writable=%d state %s", writable, d.State)
		}
		if writable == 0 && len(w.fake.deleted) != 0 {
			t.Fatalf("read-only Downloader was changed: %v", w.fake.deleted)
		}
	}
}

// The list offers Remove on a failed row, also on a read-only Downloader.
func TestDownloadsViewFailedRowCanBeRemoved(t *testing.T) {
	t.Parallel()
	for _, writable := range []int{1, 0} {
		x := seed41(t, mediafiles.SlotBetterWanted, "failed")
		exec41(t, x.s, "UPDATE downloaders SET writable = ?", writable)
		if r := ownRow(t, x); !r.CanAct {
			t.Fatalf("writable=%d: failed row phase %q cannot be removed", writable, r.Phase)
		}
	}
}

// Removing a download that failed for dangerous files keeps that reason, so
// its Release stays blocked.
func TestRemoveKeepsTheDangerousReason(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET state = 'failed', state_reason = 'dangerous files: x.exe' WHERE id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(context.Background(), id, RemoveChoice{}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if d := w.download(t, id); d.State != "cleaned" || d.StateReason == nil || *d.StateReason != "dangerous files: x.exe" {
		t.Fatalf("state %s reason %v", d.State, d.StateReason)
	}
}
