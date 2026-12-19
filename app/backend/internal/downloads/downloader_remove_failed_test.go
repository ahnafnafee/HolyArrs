package downloads

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Removing a Downloader closes its failed and vanished downloads, so none is
// left in Needs attention with no button that can end it. A finished one stays
// removable by hand, and another Downloader's rows are not touched.
func TestRemoveDownloaderClosesFailedDownloads(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	a, err := Add(ctx, s, v, Input{Name: "a", Adapter: "qbittorrent", URL: "http://10.0.0.5:8080", Secret: "k"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Add(ctx, s, v, Input{Name: "b", Adapter: "qbittorrent", URL: "http://10.0.0.6:8080", Secret: "k"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	add := func(name string, dl int64, state string) {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			row := &domain.Download{DownloaderID: dl, SlotIDs: []int64{}, ExternalID: name, State: state, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
			id, err := database.Insert(tx, "downloads", row, domain.System)
			ids[name] = id
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	add("failed", a.ID, "failed")
	add("vanished", a.ID, "vanished")
	add("finished", a.ID, "finished")
	add("other", b.ID, "failed")
	add("dangerous", a.ID, "failed")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET state_reason = 'dangerous files: a.exe' WHERE id = ?", ids["dangerous"])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := Remove(ctx, s, a.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"failed": "cleaned", "vanished": "cleaned", "finished": "finished", "other": "failed", "dangerous": "cleaned"}
	for name, state := range want {
		var got string
		var cleaned sql.NullString
		if err := s.Read().QueryRow("SELECT state, cleaned_at FROM downloads WHERE id = ?", ids[name]).Scan(&got, &cleaned); err != nil {
			t.Fatal(err)
		}
		if got != state || (state == "cleaned") != cleaned.Valid {
			t.Errorf("%s: state %q cleaned_at %v, want %q", name, got, cleaned, state)
		}
	}
}

// A Slot that waits after a download that failed for dangerous files lets it
// go when the Downloader is removed; the closed row keeps its reason.
func TestRemoveDownloaderLetsWaitingSlotGo(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	if err := m.MarkFailed(context.Background(), id, domain.Actor{Kind: "user", ID: 1}, "luis"); err != nil {
		t.Fatal(err)
	}
	execQ(t, m, "UPDATE downloads SET state_reason = 'dangerous files: a.exe' WHERE id = ?", id)
	execQ(t, m, "UPDATE slots SET state = 'wanted' WHERE id = ?", w.slotID)
	if err := Remove(context.Background(), w.s, w.download(t, id).DownloaderID, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t); sl.ActiveDownloadID != nil {
		t.Fatalf("slot still tied to %d", *sl.ActiveDownloadID)
	}
}
