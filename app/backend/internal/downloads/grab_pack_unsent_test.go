package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// packOfTwo makes the world's Release a pack chosen for its Slot and one more,
// with the one grab Job that is named after the first.
func packOfTwo(t *testing.T, w *world) (second int64, grab *jobs.Run) {
	t.Helper()
	second = addSibling(t, w, w.relID)
	w.exec(t, "UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.pick_slot_ids', json_array(?, ?)) WHERE id = ?", w.slotID, second, w.relID)
	return second, &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
}

// A pack is one send for every Slot chosen for it. When a person has to look at
// why it was not sent, one Slot asks them and the others are wanted again at once
// with the same reason. One that has since been given another Release keeps it.
func TestPackNotSentTellsEverySlot(t *testing.T) {
	for name, block := range map[string]func(*testing.T, *world){
		"no Downloader has the title's tags": func(t *testing.T, w *world) {
			w.exec(t, `UPDATE downloaders SET tags = '["4k"]'`)
			tagTitle(t, w, `["anime"]`)
		},
		"the link is refused": func(t *testing.T, w *world) {
			src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "http://10.0.0.7:8080/x.torrent", http.StatusFound)
			}))
			t.Cleanup(src.Close)
			fakeDNS(t, map[string]string{"idx.example": hostPort(t, src)}, true)
			w.exec(t, `UPDATE sources SET allow_local_network = 0, url = 'http://idx.example'`)
			w.exec(t, `UPDATE releases SET link_ref = ?`, "http://idx.example:"+portOf(t, src)+"/r")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			second, grab := packOfTwo(t, w)
			otherCopy := sibling(t, w, 1)
			moved := addSibling(t, w, otherRelease(t, w))
			block(t, w)
			if err := m.HandleGrab(context.Background(), grab); err != nil {
				t.Fatalf("the Job should end, not retry: %v", err)
			}
			why := func(sl mediafiles.Slot) string {
				if sl.LastReason == nil {
					return ""
				}
				return *sl.LastReason
			}
			a := w.slot(t)
			if a.State != mediafiles.SlotNeedsADecision || why(a) == "" {
				t.Fatalf("the first Slot is %s with the reason %q, want it to need a decision", a.State, why(a))
			}
			for _, id := range []int64{second, otherCopy} {
				if b := slotByID(t, w, id); b.State != mediafiles.SlotWanted || why(b) != why(a) {
					t.Errorf("Slot %d is %s with the reason %q, want wanted with %q", id, b.State, why(b), why(a))
				}
			}
			if st := slotByID(t, w, moved).State; st != mediafiles.SlotChosen {
				t.Errorf("the Slot with another Release is %s, want still chosen", st)
			}
		})
	}
}

// While a pack waits to be sent, the Slot its Job is named after takes another
// Release. The pack is still sent for the others chosen for it: its own copy's
// first, else another copy's that no Job asks for. A Slot it was turned down for
// is passed by.
func TestPackSentForTheRestWhenItsFirstSlotMovedOn(t *testing.T) {
	const moveOn = "UPDATE slots SET state = 'wanted', chosen_release_id = NULL WHERE id = ?"
	for name, c := range map[string]struct {
		secondMoved            bool
		turnedDownFor, sentFor string
	}{
		"its own copy first":                    {sentFor: "second"},
		"then another copy":                     {secondMoved: true, sentFor: "other copy"},
		"not one turned down":                   {turnedDownFor: "all"},
		"one turned down for the first":         {turnedDownFor: "first", sentFor: "second"},
		"not for the one it is turned down for": {turnedDownFor: "second", sentFor: "other copy"},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			slots := map[string]int64{"first": w.slotID, "other copy": sibling(t, w, 1)}
			second, grab := packOfTwo(t, w)
			slots["second"] = second
			w.exec(t, moveOn, w.slotID)
			if c.secondMoved {
				w.exec(t, moveOn, second)
			}
			if c.turnedDownFor != "" {
				w.exec(t, "UPDATE releases SET state = 'turned_down' WHERE id = ?", w.relID)
			}
			if id := slots[c.turnedDownFor]; id > 0 {
				w.exec(t, "UPDATE releases SET verdict = json_set(verdict, '$.turned_down_slot_ids', json_array(?)) WHERE id = ?", id, w.relID)
			}
			if err := m.HandleGrab(context.Background(), grab); err != nil {
				t.Fatal(err)
			}
			if st := w.slot(t).State; st != mediafiles.SlotWanted {
				t.Errorf("the Slot that moved on is %s, want it left alone", st)
			}
			var got, want []int64
			if w.countDownloads(t) > 0 {
				got = w.download(t, 1).SlotIDs
			}
			if id := slots[c.sentFor]; id > 0 {
				want = []int64{id}
			}
			if !slices.Equal(got, want) {
				t.Errorf("the pack was sent for %v, want %v", got, want)
			}
		})
	}
}

// Two copies can choose the same pack, each with a Job of its own. When the send
// for one copy gives up, the other copy's Slots stay for theirs.
func TestPackNotSentLeavesTheOtherCopysPack(t *testing.T) {
	w, m := setup(t)
	first, second := sibling(t, w, 1), addSibling(t, w, w.relID)
	w.exec(t, "UPDATE slots SET version_id = (SELECT version_id FROM slots WHERE id = ?) WHERE id = ?", first, second)
	w.exec(t, `INSERT INTO jobs(kind, state, subject, params, run_after, asked_by, created_at, created_by, updated_at, updated_by)
		VALUES('grab', 'queued', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system', '2026-10-12T10:00:00Z', 'system')`, first, w.relID)
	m.giveUp(context.Background(), w.slotID, w.relID, "the torrent belongs to another download", false, domain.System)
	if st := w.slot(t).State; st != mediafiles.SlotWanted {
		t.Errorf("the Slot that was not sent is %s, want wanted", st)
	}
	for _, id := range []int64{first, second} {
		if st := slotByID(t, w, id).State; st != mediafiles.SlotChosen {
			t.Errorf("the other copy's Slot %d is %s, want still chosen", id, st)
		}
	}
}
