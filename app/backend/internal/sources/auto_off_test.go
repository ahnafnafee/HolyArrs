package sources

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// With automatic downloads off a search lists the Release and chooses nothing;
// switched on again, the same search chooses it.
func TestSearch_AutoDownloadsOffChoosesNothing(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	setSetting(t, f, SettingAutoDownloads, "false")
	chosen := 0
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { chosen++ }}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	sl := slotState(t, f)
	if got := relByName(t, f, web1080); chosen != 0 || got.State != "passed_over" {
		t.Fatalf("chosen %d release %s", chosen, got.State)
	}
	if sl.State != mediafiles.SlotWanted || sl.LastReason == nil || *sl.LastReason != autoOffWhy {
		t.Fatalf("slot %s %v", sl.State, sl.LastReason)
	}
	setSetting(t, f, SettingAutoDownloads, "true")
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	if sl := slotState(t, f); sl.State != mediafiles.SlotChosen || chosen != 1 {
		t.Fatalf("slot %s chosen %d", sl.State, chosen)
	}
}

// A Release already held when automatic downloads go off is not sent when its
// wait is over: the Slot looks again and says why.
func TestGrabHeld_AutoDownloadsOff(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf())
	f := seed(t, lf.url(t))
	ctx := context.Background()
	if err := f.s.Write(ctx, func(tx *sql.Tx) error {
		rel := &domain.Release{SourceID: f.srcID, Name: web1080, LinkRef: "x", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: []int64{f.slotID}, FoundBy: "feed", State: "held", Verdict: map[string]any{}}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = ? WHERE id = ?", rel.ID, database.FormatTime(time.Now().Add(-time.Minute)), f.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	setSetting(t, f, SettingAutoDownloads, "false")
	chosen := 0
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { chosen++ }}
	n, err := sr.grabHeld(ctx, domain.System, nil, time.Now().UTC())
	sl := slotState(t, f)
	if err != nil || n != 0 || chosen != 0 || sl.State != mediafiles.SlotWanted || sl.HeldReleaseID != nil || sl.LastReason == nil || *sl.LastReason != autoOffWhy {
		t.Fatalf("n %d chosen %d slot %s held %v reason %v err %v", n, chosen, sl.State, sl.HeldReleaseID, sl.LastReason, err)
	}
}
