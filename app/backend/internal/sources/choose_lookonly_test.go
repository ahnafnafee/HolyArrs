package sources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A hand pick into a look-only Library folder is refused at once, with the
// look-only reason, and the Slot is left as it was: nothing reads Sent.
func TestChooseRefusesALookOnlyFolder(t *testing.T) {
	const name = "Dune 2021 1080p WEB-DL H.264-GRP"
	lf := &liveFeed{}
	lf.set(feedOf(item(name, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	rel := relByName(t, f, name)
	exec(t, f, "UPDATE library_folders SET look_only = 1")
	var before string
	_ = f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", f.slotID).Scan(&before)
	for _, force := range []bool{false, true} {
		_, err := (&Searcher{Store: f.s}).Choose(context.Background(), rel.ID, f.slotID, force, domain.System)
		if !errors.Is(err, ErrBusy) || !errors.Is(err, mediafiles.ErrLookOnly) {
			t.Fatalf("force=%v: %v, want look-only", force, err)
		}
	}
	var after string
	_ = f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", f.slotID).Scan(&after)
	if after != before {
		t.Fatalf("slot went %s -> %s", before, after)
	}
	if got := relByName(t, f, name).State; got == "chosen" {
		t.Fatalf("release %s", got)
	}
}

// A hand Search that may pick skips a look-only Slot before it asks any Source:
// the Slot keeps its state and nothing is chosen. A listing search still runs.
func TestSearchSkipsALookOnlySlot(t *testing.T) {
	const name = "Dune 2021 1080p WEB-DL H.264-GRP"
	lf := &liveFeed{}
	lf.set(feedOf(item(name, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	exec(t, f, "UPDATE library_folders SET look_only = 1")
	var before string
	_ = f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", f.slotID).Scan(&before)
	j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"by_hand": true})
	if got, _ := j.Result["skipped"].(string); got != mediafiles.ErrLookOnly.Error() {
		t.Fatalf("result %v", j.Result)
	}
	var after string
	var chosen any
	_ = f.s.Read().QueryRow("SELECT state, chosen_release_id FROM slots WHERE id = ?", f.slotID).Scan(&after, &chosen)
	if after != before || chosen != nil {
		t.Fatalf("slot %s -> %s, chosen %v", before, after, chosen)
	}
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	relByName(t, f, name) // the listing search stored it for a person to see
}

// Every pick goes through the same check inside its write, so an automatic
// pick for a look-only Slot is refused too.
func TestSettleChosenRefusesALookOnlySlot(t *testing.T) {
	const name = "Dune 2021 1080p WEB-DL H.264-GRP"
	lf := &liveFeed{}
	lf.set(feedOf(item(name, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	rel := relByName(t, f, name)
	exec(t, f, "UPDATE library_folders SET look_only = 1")
	exec(t, f, "UPDATE slots SET state = 'searching' WHERE id = ?", f.slotID)
	err := sr.settleChosen(context.Background(), f.slotID, rel.ID, name, domain.System)
	if !errors.Is(err, ErrBusy) || !errors.Is(err, mediafiles.ErrLookOnly) {
		t.Fatalf("settle: %v", err)
	}
}
