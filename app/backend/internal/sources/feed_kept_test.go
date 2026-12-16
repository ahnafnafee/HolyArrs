package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie whose only looking copy is no longer kept up to date takes nothing
// from the feed, and the Release is counted as not kept, as for a show.
func TestFeed_MovieNotKept(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	exec(t, f, "UPDATE versions SET keep_up_to_date = 0")
	var chosen []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { chosen = append(chosen, rel) }}
	j := runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted || len(chosen) != 0 {
		t.Fatalf("slot %s, chosen %v: a stopped copy took a feed Release", st, chosen)
	}
	var data struct {
		Dropped map[string]int `json:"dropped"`
	}
	raw := resultJSON(t, j)
	_ = json.Unmarshal([]byte(raw), &data)
	if data.Dropped[dropNotKept] != 1 {
		t.Fatalf("dropped %v (%s)", data.Dropped, raw)
	}
}

// A movie with a stopped copy and a kept one takes the feed Release for the
// kept one only.
func TestFeed_MovieOnlyKeptVersion(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	second := addMovieVersion(t, f, "Second")
	exec(t, f, "UPDATE versions SET keep_up_to_date = 0 WHERE is_main = 1")
	sr := &Searcher{Store: f.s}
	j := runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Fatalf("stopped copy: slot %s, want wanted", st)
	}
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), f.s.Read(), "slots", second, &sl); err != nil {
		t.Fatal(err)
	}
	if sl.State != mediafiles.SlotChosen {
		t.Fatalf("kept copy: slot %s, want chosen", sl.State)
	}
}

// A Release held for a copy that stopped being kept up to date during the
// wait is not grabbed when the wait ends, and the Slot leaves the wait.
func TestGrabHeld_NotKept(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(tv720, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	waitMinutes(t, f, 60)
	var chosen []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { chosen = append(chosen, rel) }}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if st := slotState(t, f).State; st != mediafiles.SlotHeld {
		t.Fatalf("after the first feed check: slot %s, want held", st)
	}
	exec(t, f, "UPDATE versions SET keep_up_to_date = 0")
	exec(t, f, "UPDATE slots SET next_try_at = ? WHERE id = ?", database.FormatTime(time.Now().Add(-time.Minute)), f.slotID)
	lf.set(feedOf())
	j := runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	sl := slotState(t, f)
	if sl.State != mediafiles.SlotWanted || sl.HeldReleaseID != nil || len(chosen) != 0 {
		t.Fatalf("slot %s, held %v, chosen %v: the wait of a stopped copy was grabbed", sl.State, sl.HeldReleaseID, chosen)
	}
}

// addMovieVersion adds a second Version, kept up to date, to the seeded
// movie, with its own wanted Slot, and returns that Slot.
func addMovieVersion(t *testing.T, f fixture, label string) int64 {
	t.Helper()
	var slotID int64
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var main mediafiles.Slot
		if err := database.Get(context.Background(), tx, "slots", f.slotID, &main); err != nil {
			return err
		}
		var v mediafiles.Version
		if err := database.Get(context.Background(), tx, "versions", main.VersionID, &v); err != nil {
			return err
		}
		v.ID, v.Label, v.FolderName, v.IsMain = 0, label, v.FolderName+" "+label, false
		if _, err := database.Insert(tx, "versions", &v, domain.System); err != nil {
			return err
		}
		sl := &mediafiles.Slot{ItemID: main.ItemID, VersionID: v.ID, State: mediafiles.SlotWanted}
		if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
			return err
		}
		slotID = sl.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return slotID
}

// A Slot kept on its own (slot override on) under a stopped Version is still grabbed.
func TestGrabHeld_SlotKeptOnItsOwn(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(tv720, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	waitMinutes(t, f, 60)
	var chosen []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { chosen = append(chosen, rel) }}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if st := slotState(t, f).State; st != mediafiles.SlotHeld {
		t.Fatalf("slot %s, want held", st)
	}
	exec(t, f, "UPDATE versions SET keep_up_to_date = 0")
	exec(t, f, "UPDATE slots SET keep_up_to_date = 1, next_try_at = ? WHERE id = ?", "2000-01-01T00:00:00Z", f.slotID)
	lf.set(feedOf())
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if st := slotState(t, f).State; st == mediafiles.SlotWanted || st == mediafiles.SlotHeld {
		t.Fatalf("slot %s, chosen %v: an override-kept Slot was dropped", st, chosen)
	}
}

// A held Slot that already has a file goes back to In library, not Wanted.
func TestGrabHeld_NotKeptWithFile(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(tv720, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	waitMinutes(t, f, 60)
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if st := slotState(t, f).State; st != mediafiles.SlotHeld {
		t.Fatalf("slot %s, want held", st)
	}
	exec(t, f, `INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state)
		SELECT '2026-01-01T00:00:00Z','system','2026-01-01T00:00:00Z','system', version_id, 'x/x.mkv','2026-01-01T00:00:00Z','imported','move','present' FROM slots WHERE id = ?`, f.slotID)
	exec(t, f, "UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = ?", f.slotID)
	exec(t, f, "UPDATE versions SET keep_up_to_date = 0")
	exec(t, f, "UPDATE slots SET next_try_at = ? WHERE id = ?", "2000-01-01T00:00:00Z", f.slotID)
	lf.set(feedOf())
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if sl := slotState(t, f); sl.State != mediafiles.SlotInLibrary || sl.HeldReleaseID != nil {
		t.Fatalf("slot %s held %v, want in_library", sl.State, sl.HeldReleaseID)
	}
}
