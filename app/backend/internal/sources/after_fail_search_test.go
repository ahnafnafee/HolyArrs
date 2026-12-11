package sources

import (
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// TestSearch_AfterFailedDownload checks that the next search picks the next Release, never picks a turned-down one, and leaves the Slot needing a decision when nothing is left.
func TestSearch_AfterFailedDownload(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, ""), item(br1080, time.Now().Add(-2*time.Hour), 40, "")))
	f := seed(t, lf.url(t))
	j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	if j.State != "done" {
		t.Fatalf("show search %s", j.State)
	}
	exec(t, f, "UPDATE releases SET state = 'turned_down' WHERE name = ?", br1080)
	exec(t, f, "UPDATE slots SET state = 'failed' WHERE id = ?", f.slotID)
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	if j.State != "done" || slotState(t, f).State != mediafiles.SlotChosen || relByName(t, f, web1080).State != "chosen" {
		t.Fatalf("next Release not chosen: job %s, slot %s, %s", j.State, slotState(t, f).State, relByName(t, f, web1080).State)
	}
	exec(t, f, "UPDATE releases SET state = 'turned_down' WHERE name = ?", web1080)
	exec(t, f, "UPDATE slots SET state = 'failed' WHERE id = ?", f.slotID)
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	sl := slotState(t, f)
	if j.State != "done" || sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil {
		t.Fatalf("want needs a decision, got %s (%v)", sl.State, sl.LastReason)
	}
}

// TestSearch_AfterFailedDownloadKeepsWaiting checks the "keep waiting" choice:
// when nothing else passes after a failed download, the Slot is wanted again
// instead of needing a decision, and a later search still never picks the
// turned-down Release.
func TestSearch_AfterFailedDownloadKeepsWaiting(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, "")))
	f := seed(t, lf.url(t))
	setSetting(t, f, SettingFailedNothingPasses, "wait")
	j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	if j.State != "done" {
		t.Fatalf("first search %s", j.State)
	}
	exec(t, f, "UPDATE releases SET state = 'turned_down' WHERE name = ?", web1080)
	exec(t, f, "UPDATE slots SET state = 'failed' WHERE id = ?", f.slotID)
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	sl := slotState(t, f)
	if j.State != "done" || sl.State != mediafiles.SlotWanted || sl.LastReason == nil || !strings.HasSuffix(*sl.LastReason, "waiting for a new one (setting)") {
		t.Fatalf("want wanted while waiting, got %s (%v)", sl.State, sl.LastReason)
	}
	// The nightly search or the feed check comes back to it: still nothing.
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	if sl := slotState(t, f); j.State != "done" || sl.State != mediafiles.SlotWanted || relByName(t, f, web1080).State == "chosen" {
		t.Fatalf("later search: slot %s, release %s", sl.State, relByName(t, f, web1080).State)
	}
	// "ask" (the default) still hands it to a person.
	setSetting(t, f, SettingFailedNothingPasses, "ask")
	exec(t, f, "UPDATE slots SET state = 'failed' WHERE id = ?", f.slotID)
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	if sl := slotState(t, f); j.State != "done" || sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("ask: want needs a decision, got %s", sl.State)
	}
}
