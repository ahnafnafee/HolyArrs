package downloads

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An upgrade reuses the title's Slot. While the Slot waits on the upgrade,
// the earlier finished download stays done instead of reading the upgrade's
// progress as its own.
func TestDownloadsViewEarlierDownloadStaysDoneDuringAnUpgrade(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotInLibrary, "finished")
	if r := ownRow(t, x); r.Phase != "done" {
		t.Fatalf("before the upgrade: %q", r.Phase)
	}
	// The Slot waits on this download itself: its place still shows.
	exec41(t, x.s, `UPDATE slots SET state = 'downloading'`)
	if r := ownRow(t, x); r.Phase != "waiting_to_import" || !r.CanImport {
		t.Fatalf("own Slot: %q can import %v", r.Phase, r.CanImport)
	}
	// The upgrade is a second download on the same Slot.
	exec41(t, x.s, `CREATE TEMP TABLE up AS SELECT * FROM downloads WHERE id = ?`, x.dlID)
	exec41(t, x.s, `UPDATE up SET id = NULL, external_id = 'ffffffffffffffffffffffffffffffffffffffff', state = 'downloading', progress = 0.2`)
	exec41(t, x.s, `INSERT INTO downloads SELECT * FROM up`)
	exec41(t, x.s, `UPDATE slots SET active_download_id = (SELECT max(id) FROM downloads)`)
	for _, state := range []string{"chosen", "downloading", "importing"} {
		exec41(t, x.s, `UPDATE slots SET state = ?`, state)
		if r := ownRow(t, x); r.Phase != "done" || r.Label != "Done" || r.CanImport {
			t.Fatalf("slot %s during the upgrade: phase %q label %q can import %v", state, r.Phase, r.Label, r.CanImport)
		}
	}
}
