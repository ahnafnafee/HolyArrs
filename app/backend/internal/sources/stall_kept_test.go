package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// stallFixture is a movie Slot with one Release on its Source, searched once
// to store it, and the Release's stall streak set as a failed Download writes it.
func stallFixture(t *testing.T, pub time.Time, count int, last time.Time) (fixture, *domain.Subject) {
	t.Helper()
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, pub, 50, "")))
	f := seed(t, lf.url(t))
	slot := &domain.Subject{Type: "slot", ID: f.slotID}
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, map[string]any{"choose": false}); j.State != "done" {
		t.Fatalf("listing search %s", j.State)
	}
	exec(t, f, "INSERT INTO release_stalls (name, count, last_at) VALUES (?, ?, ?)", web1080, count, database.FormatTime(last))
	return f, slot
}

// When the only passing Release waits out a stall hold, the Slot stays
// wanted so the regular missing search keeps looking for another one; the
// Release itself keeps its hold and is not sent.
func TestStallHeldOnlyWinnerKeepsSlotWanted(t *testing.T) {
	f, slot := stallFixture(t, time.Now().Add(-2*time.Hour), 5, time.Now())
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, nil); j.State != "done" {
		t.Fatalf("search %s", j.State)
	}
	sl, r := slotState(t, f), relByName(t, f, web1080)
	if sl.State != mediafiles.SlotWanted || sl.HeldReleaseID != nil || sl.NextTryAt != nil {
		t.Fatalf("slot %s holding %v until %v, want wanted and holding nothing", sl.State, sl.HeldReleaseID, sl.NextTryAt)
	}
	if sl.LastReason == nil || !strings.Contains(*sl.LastReason, "held for stalling until") {
		t.Fatalf("slot reason %v, want it to say the only candidate is held for stalling", sl.LastReason)
	}
	if r.State != "held" || r.HoldUntil == nil || r.HoldUntil.Sub(time.Now().Add(7*24*time.Hour)).Abs() > 5*time.Minute {
		t.Fatalf("release %s until %v, want held for 7 days", r.State, r.HoldUntil)
	}
	// A feed check that finds the same Release leaves the Slot looking too.
	feedOn(t, f)
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil); j.State != "done" {
		t.Fatalf("feed check %s", j.State)
	}
	if sl := slotState(t, f); sl.State != mediafiles.SlotWanted || sl.ChosenReleaseID != nil {
		t.Fatalf("after a feed check: slot %s chose %v, want wanted", sl.State, sl.ChosenReleaseID)
	}
}

// A hold for any other reason still holds the Slot, also when the Release
// stalled before but its stall wait ends before the other hold does, and the
// held-Slot sweep leaves such a Slot held.
func TestNonStallHoldStillHoldsSlot(t *testing.T) {
	for _, c := range []struct {
		why   string
		count int
	}{
		{"no stalls", 0},
		{"a stall wait shorter than the protocol wait", 1},
	} {
		t.Run(c.why, func(t *testing.T) {
			// One stall waits mediafiles.StallWait(1); 10 minutes of it left, under the 60-minute protocol wait.
			f, slot := stallFixture(t, time.Now(), c.count, time.Now().Add(10*time.Minute-mediafiles.StallWait(1)))
			if c.count == 0 {
				exec(t, f, "DELETE FROM release_stalls")
			}
			waitMinutes(t, f, 60)
			sr := &Searcher{Store: f.s}
			if j := runKind(t, f, sr, jobs.KindSearchSlot, slot, nil); j.State != "done" {
				t.Fatalf("search %s", j.State)
			}
			check := func(when string) {
				t.Helper()
				sl := slotState(t, f)
				if sl.State != mediafiles.SlotHeld || sl.HeldReleaseID == nil || sl.NextTryAt == nil ||
					sl.NextTryAt.Sub(time.Now().Add(time.Hour)).Abs() > 5*time.Minute {
					t.Fatalf("%s: slot %s holding %v until %v, want held for the protocol wait", when, sl.State, sl.HeldReleaseID, sl.NextTryAt)
				}
			}
			check("after the search")
			if _, err := sr.grabHeld(context.Background(), domain.System, nil, time.Now()); err != nil {
				t.Fatal(err)
			}
			check("after the held-Slot sweep")
		})
	}
}

// A Slot an older build left held for a Release that only waits out a stall
// hold goes back to looking at the next held-Slot sweep; the Release keeps
// its hold.
func TestStallHeldSlotFromOlderBuildGoesBackToLooking(t *testing.T) {
	last := time.Now().Add(-time.Hour)
	f, _ := stallFixture(t, time.Now().Add(-2*time.Hour), 5, last)
	rel := relByName(t, f, web1080)
	until := last.Add(mediafiles.StallWait(5))
	exec(t, f, "UPDATE releases SET state = 'held', hold_until = ? WHERE id = ?", database.FormatTime(until), rel.ID)
	exec(t, f, "UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = ? WHERE id = ?", rel.ID, database.FormatTime(until), f.slotID)

	sr := &Searcher{Store: f.s}
	// The scheduler runs the held-Release Job only when its probe finds work.
	if due, _, err := sr.ProbeGrabHeld(context.Background(), time.Now()); err != nil || !due {
		t.Fatalf("probe before the sweep: due %v, err %v; want due", due, err)
	}
	if _, err := sr.grabHeld(context.Background(), domain.System, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if due, _, err := sr.ProbeGrabHeld(context.Background(), time.Now()); err != nil || due {
		t.Fatalf("probe after the sweep: due %v, err %v; want nothing due", due, err)
	}
	sl, r := slotState(t, f), relByName(t, f, web1080)
	if sl.State != mediafiles.SlotWanted || sl.HeldReleaseID != nil || sl.NextTryAt != nil {
		t.Fatalf("slot %s holding %v until %v, want wanted and holding nothing", sl.State, sl.HeldReleaseID, sl.NextTryAt)
	}
	if sl.LastReason == nil || !strings.Contains(*sl.LastReason, "held for stalling until") {
		t.Fatalf("slot reason %v", sl.LastReason)
	}
	if r.State != "held" || r.HoldUntil == nil || r.HoldUntil.Sub(until).Abs() > time.Second {
		t.Fatalf("release %s until %v, want still held until %v", r.State, r.HoldUntil, until)
	}
}

// A season or feed pick puts a stall-held Release after the others too, so
// the next best one takes the episodes while the hold lasts.
func TestPickShowPutsStallHeldLast(t *testing.T) {
	f := seed(t, (&liveFeed{}).url(t))
	until := time.Now().Add(24 * time.Hour)
	all := []found{{item: Item{Title: "top"}}, {item: Item{Title: "next"}}}
	vs := []mediafiles.Verdict{
		{Passed: true, Rank: 1, SlotIDs: []int64{1, 2}, HoldUntil: &until,
			Reasons: []mediafiles.Reason{{Rule: "stalled", Effect: "hold"}}},
		{Passed: true, Rank: 2, SlotIDs: []int64{1, 2}},
	}
	picks := (&Searcher{Store: f.s}).pickShow(context.Background(), all, vs, time.Now())
	if len(picks) != 1 || picks[0].idx != 1 || picks[0].held {
		t.Fatalf("picks %+v, want only the next best Release, not held", picks)
	}
}

// A Slot already held for another Release keeps that hold when the search's
// only winner waits out a stall hold: the other Release is still due.
func TestKeepLookingLeavesAnotherHold(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, old, 50, ""), item(br1080, old, 50, "")))
	f := seed(t, lf.url(t))
	slot := &domain.Subject{Type: "slot", ID: f.slotID}
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, map[string]any{"choose": false}); j.State != "done" {
		t.Fatalf("listing search %s", j.State)
	}
	stalled, other := relByName(t, f, web1080), relByName(t, f, br1080)
	due := time.Now().Add(time.Hour)
	exec(t, f, "UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = ? WHERE id = ?",
		other.ID, database.FormatTime(due), f.slotID)
	err := (&Searcher{Store: f.s}).keepLooking(context.Background(), []int64{f.slotID}, stalled.ID, web1080,
		time.Now().Add(7*24*time.Hour), domain.System)
	if !errors.Is(err, errKeptLooking) {
		t.Fatalf("keepLooking: %v", err)
	}
	if sl := slotState(t, f); sl.State != mediafiles.SlotHeld || sl.HeldReleaseID == nil || *sl.HeldReleaseID != other.ID {
		t.Fatalf("slot %s holding %v, want still held for release %d", sl.State, sl.HeldReleaseID, other.ID)
	}
}

// A Release held because every Downloader of its protocol stalled gives way to
// a passing Release of the other protocol; with only dead-route Releases, the
// best of them is still held, as before.
func TestDeadRouteGivesWayToOtherProtocol(t *testing.T) {
	f := seed(t, (&liveFeed{}).url(t))
	until := time.Now().Add(20 * time.Hour)
	dead := func() mediafiles.Verdict {
		return mediafiles.Verdict{Passed: true, HoldUntil: &until, Outcome: "held", SlotIDs: []int64{1},
			Reasons: []mediafiles.Reason{{Step: "wait", Rule: "dead_route", Effect: "hold"}}}
	}
	sr := &Searcher{Store: f.s}
	all := []found{{item: Item{Title: "torrent top", Protocol: "torrent"}}, {item: Item{Title: "usenet next", Protocol: "usenet"}}}
	vs := []mediafiles.Verdict{dead(), {Passed: true, SlotIDs: []int64{1}}}
	vs[0].Rank, vs[1].Rank = 1, 2
	if w := sr.pickWinner(context.Background(), all, vs, time.Now()); w != 1 || vs[1].Outcome != "chosen" {
		t.Fatalf("single pick: winner %d outcome %q, want the Usenet one chosen", w, vs[1].Outcome)
	}
	vs = []mediafiles.Verdict{dead(), {Passed: true, SlotIDs: []int64{1}}}
	vs[0].Rank, vs[1].Rank = 1, 2
	if picks := sr.pickShow(context.Background(), all, vs, time.Now()); len(picks) != 1 || picks[0].idx != 1 || picks[0].held {
		t.Fatalf("show pick: %+v, want the Usenet one, not held", picks)
	}
	all[1].item.Protocol = "torrent"
	vs = []mediafiles.Verdict{dead(), dead()}
	vs[0].Rank, vs[1].Rank = 1, 2
	if w := sr.pickWinner(context.Background(), all, vs, time.Now()); w != 0 || vs[0].HoldUntil == nil {
		t.Fatalf("both on the dead route: winner %d, want the top one, still held", w)
	}
}
