package sources

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Slot wanted again after its send failed is given the same Release once more
// and the grab starts. A Slot that moved on, or a Release turned down, is refused.
func TestResendChoosesTheEarlierReleaseAgain(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(br1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	ctx := context.Background()
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	rel := relByName(t, f, br1080)
	var picked []int64
	sr.OnChosen = func(_ context.Context, _, id int64) { picked = append(picked, id) }

	// Still chosen: nothing to send again.
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); !errors.Is(err, ErrBusy) || len(picked) != 0 {
		t.Fatalf("a chosen Slot: %v, picked %v", err, picked)
	}
	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, last_reason = 'not sent: the Downloader did not answer'")
	setSetting(t, f, SettingAutoDownloads, "false")
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); !errors.Is(err, ErrBusy) || len(picked) != 0 {
		t.Fatalf("with automatic downloads off: %v, picked %v", err, picked)
	}
	setSetting(t, f, SettingAutoDownloads, "true")
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	sl := slotState(t, f)
	if sl.State != mediafiles.SlotChosen || sl.ChosenReleaseID == nil || *sl.ChosenReleaseID != rel.ID || len(picked) != 1 || picked[0] != rel.ID {
		t.Fatalf("slot %s %v, picked %v", sl.State, sl.ChosenReleaseID, picked)
	}

	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL")
	if err := sr.TurnDown(ctx, rel.ID, "bad audio", domain.System); err != nil {
		t.Fatal(err)
	}
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); !errors.Is(err, ErrBusy) || len(picked) != 1 {
		t.Fatalf("a turned-down Release: %v, picked %v", err, picked)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Fatalf("slot %s after a refused re-send", st)
	}
}

// A season pack lost its send for every Slot it was chosen for. Sending it again
// chooses the others still waiting after that lost send too, so one grab takes
// them all; a Slot that moved on, or lost a different send, is left alone.
func TestResendChoosesTheWholePackAgain(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(br1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	ctx := context.Background()
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	rel := relByName(t, f, br1080)
	var ids []int64
	for i, reason := range []string{"not sent: the Downloader did not answer", "not sent: the Downloader did not answer", "a person asked to search again"} {
		var vid, sid int64
		if err := f.s.Read().QueryRow(`SELECT version_id FROM slots WHERE id = ?`, f.slotID).Scan(&vid); err != nil {
			t.Fatal(err)
		}
		exec(t, f, `INSERT INTO versions(created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
			SELECT created_at, created_by, updated_at, updated_by, title_id, label || ?, pick_rules_id, library_folder_id, folder_name || ?, 0 FROM versions WHERE id = ?`, i, i, vid)
		exec(t, f, `INSERT INTO slots(created_at, created_by, updated_at, updated_by, item_id, version_id, state, last_reason)
			SELECT created_at, created_by, updated_at, updated_by, item_id, (SELECT max(id) FROM versions), 'wanted', ? FROM slots WHERE id = ?`, reason, f.slotID)
		if err := f.s.Read().QueryRow(`SELECT max(id) FROM slots`).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sid)
	}
	exec(t, f, "UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.pick_slot_ids', json_array(?, ?, ?, ?)) WHERE id = ?", f.slotID, ids[0], ids[1], ids[2], rel.ID)
	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, last_reason = 'not sent: the Downloader did not answer' WHERE id = ?", f.slotID)
	exec(t, f, "UPDATE slots SET state = 'chosen' WHERE id = ?", ids[1]) // moved on meanwhile
	var picked []int64
	sr.OnChosen = func(_ context.Context, _, id int64) { picked = append(picked, id) }
	rel = relByName(t, f, br1080)
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(picked) != 1 {
		t.Fatalf("one grab for the pack, got %d", len(picked))
	}
	want := map[int64]string{f.slotID: "chosen", ids[0]: "chosen", ids[2]: "wanted"}
	for id, st := range want {
		var got string
		var chosen sql.NullInt64
		if err := f.s.Read().QueryRow("SELECT state, chosen_release_id FROM slots WHERE id = ?", id).Scan(&got, &chosen); err != nil {
			t.Fatal(err)
		}
		if got != st || st == "chosen" && chosen.Int64 != rel.ID {
			t.Fatalf("slot %d: %s for %d, want %s", id, got, chosen.Int64, st)
		}
	}
}
