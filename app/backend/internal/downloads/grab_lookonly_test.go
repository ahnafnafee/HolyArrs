package downloads

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A grab for a Slot in a look-only Library folder sends nothing, and says so at
// once: the Slot goes back to wanted with the look-only reason, the Release is
// passed over, and the Downloader is never called.
func TestGrabLookOnlyFolderSaysWhy(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE library_folders SET look_only = 1")
	if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
		t.Fatalf("the refusal ends the Job without a retry: %v", err)
	}
	s := w.slot(t)
	if s.State != mediafiles.SlotWanted || s.ChosenReleaseID != nil {
		t.Fatalf("slot %s, chosen %v", s.State, s.ChosenReleaseID)
	}
	if st, _ := w.releaseState(t); st != "passed_over" {
		t.Fatalf("release %s", st)
	}
	if len(w.fake.added) != 0 {
		t.Fatalf("sent anyway: %v", w.fake.added)
	}
	var reason string
	if err := w.s.Read().QueryRow("SELECT coalesce(last_reason, '') FROM slots WHERE id = ?", w.slotID).Scan(&reason); err != nil || !strings.Contains(reason, "look-only") {
		t.Fatalf("reason %q", reason)
	}
}
