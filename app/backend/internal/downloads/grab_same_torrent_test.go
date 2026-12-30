package downloads

import (
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A send refused while the Slot's stalled torrent is still in the Downloader
// leaves the Slot stalled, so its files are imported when the torrent wakes up,
// and Act after still fails it.
func TestRefusedSendKeepsTheStalledDownload(t *testing.T) {
	for _, finishes := range []bool{true, false} {
		w, m, ctx, id := grabStalled(t)
		var again domain.Release
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			if err := database.Get(ctx, tx, "releases", w.relID, &again); err != nil {
				return err
			}
			again.ID = 0
			if _, err := database.Insert(tx, "releases", &again, domain.System); err != nil {
				return err
			}
			if err := mediafiles.MoveSlotTx(tx, w.slotID, mediafiles.SlotSearching, "searching", domain.System); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE slots SET chosen_release_id = ? WHERE id = ?", again.ID, w.slotID); err != nil {
				return err
			}
			return mediafiles.MoveSlotTx(tx, w.slotID, mediafiles.SlotChosen, "chosen", domain.System)
		}); err != nil {
			t.Fatal(err)
		}
		_, err := m.Grab(ctx, w.slotID, again.ID, domain.System)
		if err == nil {
			t.Fatal("the same torrent was sent twice")
		}
		m.giveUp(ctx, w.slotID, again.ID, err.Error(), false, domain.System)
		if sl := w.slot(t); sl.State != mediafiles.SlotStalled || sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != id {
			t.Fatalf("slot %s on %v, want stalled on %d", sl.State, sl.ActiveDownloadID, id)
		}
		if finishes {
			finishAndCheck(t, ctx, w, m, id)
			continue
		}
		w.clock = w.clock.Add(m.ActAfter)
		mustSync(t, ctx, m)
		if d, sl := w.download(t, id), w.slot(t); d.State != "failed" || sl.State != mediafiles.SlotFailed {
			t.Fatalf("after Act after: download %s, slot %s, want both failed", d.State, sl.State)
		}
	}
}
