package downloads

import (
	"context"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func failedEvents(t *testing.T, w *world) int {
	t.Helper()
	evs, _, err := w.s.Events(context.Background(), database.EventFilter{Kinds: []string{"download_failed"}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return len(evs)
}

// A Release turned down while its send waits is not sent for the Slots it was
// turned down for. They are wanted again at once, without a failed-download notice.
func TestGrabLeavesOutWhatWasTurnedDown(t *testing.T) {
	for name, c := range map[string]struct {
		downFor string // "" for the whole Release
		sentFor string
	}{
		"whole":                  {},
		"for the first episode":  {downFor: "first", sentFor: "second"},
		"for the second episode": {downFor: "second", sentFor: "first"},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			second, grab := packOfTwo(t, w)
			slots := map[string]int64{"first": w.slotID, "second": second}
			w.exec(t, "UPDATE releases SET matched_slot_ids = json_array(?, ?) WHERE id = ?", w.slotID, second, w.relID)
			sr := &sources.Searcher{Store: w.s}
			if err := sr.TurnDownFor(context.Background(), w.relID, slots[c.downFor], "bad audio", domain.System); err != nil {
				t.Fatal(err)
			}
			if err := m.HandleGrab(context.Background(), grab); err != nil {
				t.Fatal(err)
			}
			var got, want []int64
			if w.countDownloads(t) > 0 {
				got = w.download(t, 1).SlotIDs
			}
			if c.sentFor != "" {
				want = []int64{slots[c.sentFor]}
			}
			if !slices.Equal(got, want) {
				t.Errorf("sent for %v, want %v", got, want)
			}
			for n, id := range slots {
				st := mediafiles.SlotWanted
				if n == c.sentFor {
					st = mediafiles.SlotDownloading
				}
				if sl := slotByID(t, w, id); sl.State != st {
					t.Errorf("the %s Slot is %s, want %s", n, sl.State, st)
				}
			}
			if n := failedEvents(t, w); n > 0 {
				t.Errorf("%d failed-download events for a turn-down", n)
			}
		})
	}
}

// A Release whose download fails is turned down whole, also when it was turned down
// for one episode before, so it is not picked for the others again. A reason a
// person gave meanwhile stays, since theirs says more than the failure does.
func TestFailedReleaseIsTurnedDownWhole(t *testing.T) {
	const person, failure = "wrong show", "the download failed: the archive is broken"
	for name, c := range map[string]struct {
		slotID int64 // turned down for this Slot, 0 for whole, -1 for not at all
		again  bool  // and chosen again for the others since
		want   string
	}{
		"not turned down":                        {slotID: -1, want: failure},
		"whole by a person":                      {slotID: 0, want: person},
		"for one episode by a person":            {slotID: 999, want: person},
		"for one episode, chosen for the others": {slotID: 999, again: true, want: failure},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			grabbed(t, w, m)
			w.exec(t, "UPDATE releases SET matched_slot_ids = json_array(?, 999) WHERE id = ?", w.slotID, w.relID)
			if c.slotID >= 0 {
				if err := (&sources.Searcher{Store: w.s}).TurnDownFor(context.Background(), w.relID, c.slotID, person, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if c.again {
				w.exec(t, "UPDATE releases SET state = 'chosen' WHERE id = ?", w.relID)
			}
			d := w.download(t, 1)
			next := d
			next.State, next.StateReason = "failed", ptr("the archive is broken")
			if !m.failed(context.Background(), w.downloader(t, d.DownloaderID), d, next, settings{}, domain.System) {
				t.Fatal("the download was not failed")
			}
			rel := w.release(t)
			if rel.State != "turned_down" || len(sources.TurnedDownSlots(rel)) > 0 || rel.Verdict["turned_down_reason"] != c.want {
				t.Errorf("the Release is %s for %v with %q, want turned down whole with %q", rel.State, sources.TurnedDownSlots(rel), rel.Verdict["turned_down_reason"], c.want)
			}
		})
	}
}

// Turning a waiting Release down frees its Slots at once, not when the send is
// next tried. A send being made right now, or one with an unknown outcome, may
// already be in the Downloader, so its Slot is left to it.
func TestTurnDownFreesWaitingSlotsAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		job, attempt string
		want         mediafiles.SlotState
	}{
		"the send waits":         {job: "queued", want: mediafiles.SlotWanted},
		"the send is being made": {job: "running", want: mediafiles.SlotChosen},
		"the outcome is unknown": {job: "queued", attempt: "pending", want: mediafiles.SlotChosen},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			w.exec(t, `INSERT INTO jobs(kind, state, subject, params, run_after, asked_by, created_at, created_by, updated_at, updated_by)
				VALUES('grab', ?, json_object('type', 'slot', 'id', ?), json_object('release_id', ?), '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system')`, c.job, w.slotID, w.relID)
			if c.attempt != "" {
				var d domain.Downloader
				if err := database.Get(context.Background(), w.s.Read(), "downloaders", 1, &d); err != nil {
					t.Fatal(err)
				}
				if _, err := m.claimAttempt(context.Background(), d, w.relID, w.slotID); err != nil {
					t.Fatal(err)
				}
			}
			sr := &sources.Searcher{Store: w.s, OnTurnedDown: m.OnTurnedDown}
			if err := sr.TurnDown(context.Background(), w.relID, "bad audio", domain.System); err != nil {
				t.Fatal(err)
			}
			if st := w.slot(t).State; st != c.want {
				t.Errorf("the Slot is %s, want %s", st, c.want)
			}
			if n := failedEvents(t, w); n > 0 {
				t.Errorf("%d failed-download events for a turn-down", n)
			}
		})
	}
}

// Two copies chose the same Release. The other copy's send, being made right
// now, is left alone when this copy's Job finds the Release turned down.
func TestTurnedDownGrabLeavesTheOtherCopysSend(t *testing.T) {
	w, m := setup(t)
	_, grab := packOfTwo(t, w)
	other := sibling(t, w, 1)
	w.exec(t, `INSERT INTO jobs(kind, state, subject, params, run_after, asked_by, created_at, created_by, updated_at, updated_by)
		VALUES('grab', 'running', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system')`, other, w.relID)
	grab.Job.ID = 999
	w.exec(t, "UPDATE releases SET state = 'turned_down' WHERE id = ?", w.relID)
	if err := m.HandleGrab(context.Background(), grab); err != nil {
		t.Fatal(err)
	}
	if st := w.slot(t).State; st != mediafiles.SlotWanted || w.countDownloads(t) > 0 {
		t.Errorf("the Slot is %s with %d downloads, want wanted with none", st, w.countDownloads(t))
	}
	if st := slotByID(t, w, other).State; st != mediafiles.SlotChosen {
		t.Errorf("the other copy's Slot is %s, want still chosen", st)
	}
}

// Two episodes picked by hand from one pack have a grab Job each. While both run,
// neither sends the pack for an episode it was turned down for, and that episode
// is wanted again at once.
func TestTurnedDownPackWithTwoRunningJobs(t *testing.T) {
	for name, c := range map[string]struct {
		firstOnly bool
		want      map[string]mediafiles.SlotState
	}{
		"whole":                 {want: map[string]mediafiles.SlotState{"first": mediafiles.SlotWanted, "second": mediafiles.SlotWanted}},
		"for the first episode": {firstOnly: true, want: map[string]mediafiles.SlotState{"first": mediafiles.SlotWanted, "second": mediafiles.SlotDownloading}},
	} {
		for _, order := range [][]string{{"first", "second"}, {"second", "first"}} {
			t.Run(name+", "+order[0]+" Job first", func(t *testing.T) {
				w, m := setup(t)
				second, _ := packOfTwo(t, w)
				slots := map[string]int64{"first": w.slotID, "second": second}
				for i, n := range []string{"first", "second"} {
					w.exec(t, `INSERT INTO jobs(id, kind, state, subject, params, run_after, asked_by, created_at, created_by, updated_at, updated_by)
						VALUES(?, 'grab', 'running', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system')`, 901+i, slots[n], w.relID)
				}
				w.exec(t, "UPDATE releases SET state = 'turned_down' WHERE id = ?", w.relID)
				if c.firstOnly {
					w.exec(t, "UPDATE releases SET verdict = json_set(verdict, '$.turned_down_slot_ids', json_array(?)) WHERE id = ?", w.slotID, w.relID)
				}
				for _, n := range order {
					id := int64(901)
					if n == "second" {
						id = 902
					}
					r := &jobs.Run{Job: domain.Job{ID: id, Subject: &domain.Subject{Type: "slot", ID: slots[n]}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
					if err := m.HandleGrab(context.Background(), r); err != nil {
						t.Fatal(err)
					}
				}
				for n, st := range c.want {
					if sl := slotByID(t, w, slots[n]); sl.State != st {
						t.Errorf("the %s Slot is %s, want %s", n, sl.State, st)
					}
				}
				if c.firstOnly {
					if got := w.download(t, 1).SlotIDs; !slices.Equal(got, []int64{second}) {
						t.Errorf("the pack was sent for %v, want %v", got, []int64{second})
					}
				} else if n := w.countDownloads(t); n > 0 {
					t.Errorf("the turned-down pack was sent %d times", n)
				}
				if n := failedEvents(t, w); n > 0 {
					t.Errorf("%d failed-download events for a turn-down", n)
				}
			})
		}
	}
}
