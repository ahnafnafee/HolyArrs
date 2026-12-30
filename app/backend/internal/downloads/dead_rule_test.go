package downloads

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// deadDownload is a grabbed torrent still downloading, read from a stand-in
// client that reports j.
func deadDownload(t *testing.T, j Job, rules ...string) (*world, *Manager, int64, *seedEngine) {
	t.Helper()
	w, m := setup(t)
	id := grabbed(t, w, m)
	for _, q := range rules {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	j.ID, j.Category = hash, "holyarrs"
	if j.State == "" {
		j.State = StateDownloading
	}
	eng := &seedEngine{jobs: []Job{j}}
	m.Engine = func(domain.Downloader) (Engine, error) { return eng, nil }
	m.Forget(w.download(t, id).DownloaderID)
	return w, m, id, eng
}

func setRule(key, value string) string {
	return `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('links', '` + key + `', '` + value + `', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`
}

func TestDeadRuleOffByDefault(t *testing.T) {
	w, m, id, _ := deadDownload(t, Job{Detail: "metaDL"})
	w.advance(48 * time.Hour)
	m.deadRule(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed with the rule off: %v", d.StateReason)
	}
}

func TestDeadRuleStuckOnMetadata(t *testing.T) {
	w, m, id, _ := deadDownload(t, Job{Detail: "metaDL"}, setRule(SettingDeadMetadata, "30"))
	w.advance(29 * time.Minute)
	m.deadRule(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatal("failed too early")
	}
	w.advance(2 * time.Minute)
	m.deadRule(context.Background())
	wantFailedPath(t, w, id, "metadata", false)
}

func TestPauseSupersededTorrent(t *testing.T) {
	const replacement = "e0d30bf8704c5b4072a4ace55734837786c2ae7e"
	for _, tc := range []struct {
		name    string
		change  map[string]any
		setup   func(*testing.T, *world, int64)
		pause   bool
		pack    bool
		stall   bool
		waiting bool
	}{
		{name: "still empty", pause: true},
		{name: "stalled", stall: true, pause: true},
		{name: "normal timeout still waiting for metadata", stall: true, waiting: true, pause: true},
		{name: "normal timeout metadata arrived", stall: true, waiting: true, change: map[string]any{"state": "downloading", "size": 1000}},
		{name: "custom share action", stall: true, change: map[string]any{"ratio_limit": -2, "seeding_time_limit": -2, "inactive_seeding_time_limit": -2, "share_limit_action": "EnableSuperSeeding"}},
		{name: "custom share mode", stall: true, change: map[string]any{"ratio_limit": -2, "seeding_time_limit": -2, "inactive_seeding_time_limit": -2, "share_limits_mode": "MatchAll"}},
		{name: "client defaults", stall: true, pause: true, change: map[string]any{"ratio_limit": -2, "seeding_time_limit": -2, "inactive_seeding_time_limit": -2, "share_limit_action": "Default", "share_limits_mode": "Default"}},
		{name: "new activity", stall: true, setup: func(t *testing.T, w *world, id int64) {
			w.fake.set(hash, map[string]any{"last_activity": w.download(t, id).UpdatedAt.Unix() + 1})
		}},
		{name: "file selection changed", stall: true, setup: func(t *testing.T, w *world, _ int64) { w.fake.files[hash][0]["priority"] = 0 }},
		{name: "folder changed", stall: true, change: map[string]any{"save_path": "/different"}},
		{name: "unexpected upload", change: map[string]any{"uploaded": 10}},
		{name: "unrecognized replacement state", setup: func(t *testing.T, w *world, _ int64) { w.fake.set(replacement, map[string]any{"state": "unavailable"}) }},
		{name: "queued replacement", pause: true, setup: func(t *testing.T, w *world, _ int64) { w.fake.set(replacement, map[string]any{"state": "queuedDL"}) }},
		{name: "one track from an album", stall: true, pause: true, setup: func(t *testing.T, w *world, _ int64) {
			w.exec(t, "UPDATE releases SET parsed = json_object('kind',json_object('value','album'))")
		}},
		{name: "multi episode release", stall: true, pause: true, setup: func(t *testing.T, w *world, _ int64) {
			w.exec(t, "UPDATE releases SET parsed = json_object('kind',json_object('value','multi_episode'))")
		}},
		{name: "stall progress", stall: true, change: map[string]any{"progress": 0.25}},
		{name: "stall downloading", stall: true, change: map[string]any{"state": "downloading"}},
		{name: "stall receiving", stall: true, change: map[string]any{"dlspeed": 100}},
		{name: "stall uploading", stall: true, change: map[string]any{"upspeed": 100}},
		{name: "stall private", stall: true, change: map[string]any{"properties": map[string]any{"total_size": 1000, "is_private": true}}},
		{name: "size unknown", pause: true, change: map[string]any{
			"size": -1, "completion_on": -1, "ratio_limit": -2, "seeding_time_limit": -2, "inactive_seeding_time_limit": -2,
			"properties": map[string]any{"total_size": -1, "total_downloaded": 0, "total_uploaded": 0, "is_private": false, "completion_date": -1},
		}},
		{name: "keep stalled torrents", setup: func(t *testing.T, w *world, _ int64) { w.exec(t, setRule(SettingRemoveStalled, "false")) }},
		{name: "read only", setup: func(t *testing.T, w *world, _ int64) { w.exec(t, "UPDATE downloaders SET writable = 0") }},
		{name: "private site read as Torznab", setup: func(t *testing.T, w *world, _ int64) {
			w.exec(t, `UPDATE sources SET format = 'torznab', extra = '{"named_site":"hd-space"}'`)
		}},
		{name: "site read as Torznab that left the list", setup: func(t *testing.T, w *world, _ int64) {
			w.exec(t, `UPDATE sources SET format = 'torznab', extra = '{"named_site":"gone"}'`)
		}},
		{name: "private site", setup: func(t *testing.T, w *world, _ int64) {
			w.exec(t, `UPDATE sources SET format = 'site', extra = '{"site":"unit3d"}'`)
		}},
		{name: "source goal", setup: func(t *testing.T, w *world, _ int64) { sourceGoal(t, w, `{"minutes":60}`) }},
		{name: "shared download", setup: func(t *testing.T, w *world, id int64) { w.followingSlot(t, "downloading", id) }},
		{name: "metadata arrived", change: map[string]any{"state": "downloading", "size": 1000}},
		{name: "received data", change: map[string]any{"properties": map[string]any{"is_private": false, "total_downloaded": 1000}}},
		{name: "added again", setup: func(t *testing.T, w *world, _ int64) { w.fake.set(hash, map[string]any{"added_on": w.now().Unix()}) }},
		{name: "missing add time", change: map[string]any{"added_on": 0}},
		{name: "missing replacement", setup: func(t *testing.T, w *world, _ int64) { w.fake.drop(replacement) }},
		{name: "pack replacement", pack: true, pause: true},
		{name: "outside replacement", setup: func(t *testing.T, w *world, _ int64) { w.fake.set(replacement, map[string]any{"category": "other"}) }},
		{name: "failed replacement", setup: func(t *testing.T, w *world, _ int64) { w.fake.set(replacement, map[string]any{"state": "error"}) }},
		{name: "hybrid replacement", setup: func(t *testing.T, w *world, _ int64) { w.fake.set(replacement, map[string]any{"infohash_v1": hash}) }},
		{name: "tag added", change: map[string]any{"tags": "holyarrs-keep"}},
		{name: "private", change: map[string]any{"properties": map[string]any{"is_private": true}}},
		{name: "client goal", change: map[string]any{"ratio_limit": 2}},
		{name: "paused", change: map[string]any{"state": "stoppedDL"}},
		{name: "forced", change: map[string]any{"state": "forcedMetaDL"}},
		{name: "category changed", change: map[string]any{"category": "other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			w, m := setup(t)
			letChange(t, m)
			m.StallAfter, m.ActAfter = 0, 0
			w.setting(t, SettingRemoveFailed, "false")
			if !tc.stall {
				w.exec(t, setRule(SettingDeadMetadata, "30"))
			}
			w.exec(t, "UPDATE releases SET link_ref = ?", "magnet:?xt=urn:btih:"+hash)
			first, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			w.fake.set(hash, map[string]any{"category": "holyarrs", "added_on": w.now().Unix(), "save_path": "/downloads"})
			if tc.stall && !tc.waiting {
				w.fake.set(hash, map[string]any{"state": "stalledDL", "progress": 0.2, "size": 1000,
					"properties": map[string]any{"total_size": 1000, "total_downloaded": 200, "is_private": false}})
				w.fake.files[hash] = []map[string]any{{"name": "movie.mkv", "size": 1000, "progress": 0.2, "priority": 1}}
			} else {
				w.fake.set(hash, map[string]any{"state": "metaDL", "properties": map[string]any{"total_size": 0, "is_private": false}})
				w.fake.files[hash] = []map[string]any{}
			}
			if _, err := m.SyncOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if tc.stall {
				w.advance(24 * time.Hour)
				if _, err := m.SyncOnce(ctx); err != nil {
					t.Fatal(err)
				}
				d := w.download(t, first)
				wantFiles := 1
				if tc.waiting {
					wantFiles = 0
				}
				if d.State != "failed" || d.StateReason == nil || !strings.HasPrefix(*d.StateReason, StallPrefix) ||
					w.release(t).State != "chosen" || len(w.failedSlots) != 1 || len(d.FilesSeen) != wantFiles {
					t.Fatalf("expected a retained stalled torrent, got %s %v, release %s, files %v", d.State, d.StateReason, w.release(t).State, d.FilesSeen)
				}
			} else {
				w.advance(31 * time.Minute)
				m.deadRule(ctx)
				wantFailedPath(t, w, first, "metadata", false)
			}
			if slices.Contains(w.fake.steps, "stop "+hash) {
				t.Fatal("stopped before finding a replacement")
			}
			w.fake.set(hash, tc.change)
			w.fake.set(replacement, map[string]any{"state": "downloading", "category": "holyarrs", "size": 1000, "progress": 0.1})
			if tc.setup != nil {
				tc.setup(t, w, first)
			}
			rel := w.release(t)
			rel.ID, rel.Name, rel.State = 0, "Dune.Part.Two.2024.1080p.WEB.H265", "chosen"
			rel.InfoHash, rel.LinkRef = ptr(replacement), "magnet:?xt=urn:btih:"+replacement
			if tc.pack {
				rel.Parsed["kind"] = map[string]any{"value": "season_pack"}
			}
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := database.Insert(tx, "releases", &rel, domain.System)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			w.exec(t, "UPDATE slots SET state = 'chosen', chosen_release_id = ? WHERE id = ?", rel.ID, w.slotID)
			second, err := m.Grab(ctx, w.slotID, rel.ID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if sl := w.slot(t); sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != second || first == second {
				t.Fatal("the Slot did not move to the replacement")
			}
			if slices.Contains(w.fake.steps, "stop "+hash) != tc.pause || slices.Contains(w.fake.steps, "stop "+replacement) || len(w.fake.deleted) != 0 {
				t.Fatalf("steps %v, deleted %v, want pause of first torrent: %v", w.fake.steps, w.fake.deleted, tc.pause)
			}
		})
	}
}

func retainedPause(t *testing.T) (*world, *Manager) {
	t.Helper()
	w, m := setup(t)
	letChange(t, m)
	w.setting(t, SettingRemoveFailed, "false")
	w.exec(t, "UPDATE releases SET link_ref = ?", "magnet:?xt=urn:btih:"+hash)
	first := grabbed(t, w, m)
	w.exec(t, "UPDATE downloads SET state = 'failed', state_reason = 'no progress for 24 hours', category = 'holyarrs' WHERE id = ?", first)
	w.fake.set(hash, map[string]any{"state": "stoppedDL", "category": "holyarrs"})
	w.exec(t, "UPDATE slots SET state='chosen', chosen_release_id=? WHERE id=?", w.relID, w.slotID)
	w.exec(t, "UPDATE releases SET state='chosen' WHERE id=?", w.relID)
	return w, m
}

// A retry may choose the first torrent again. It could have been paused by
// HolyArrs or by the owner, so never leave the slot silently waiting for it.
func TestRetryRetainedPause(t *testing.T) {
	ctx := context.Background()
	w, m := retainedPause(t)
	steps := len(w.fake.steps)
	if err := m.HandleGrab(ctx, grabRun(w, 1)); err != nil {
		t.Fatal(err)
	}
	sl := w.slot(t)
	if sl.ActiveDownloadID != nil || sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil || !strings.Contains(*sl.LastReason, "paused") || len(w.fake.steps) != steps {
		t.Fatalf("retry left slot %s, reason %v, steps %v", sl.State, sl.LastReason, w.fake.steps[steps:])
	}
}

// A pack gets the same refusal as a single item; the decision then moves every
// Slot chosen for it (see TestPausedPackDecisionMovesEverySlot).
func TestPausedRetryCoversPack(t *testing.T) {
	w, m := retainedPause(t)
	rel := domain.Release{Parsed: map[string]any{"kind": map[string]any{"value": "season_pack"}}}
	dr := domain.Downloader{ID: 1, Adapter: "qbittorrent"}
	j := Job{ID: hash, Detail: "stoppedDL"}
	for name, r := range map[string]domain.Release{"single": {}, "pack": rel} {
		if err := m.pausedRetry(context.Background(), dr, r, w.slotID, j); err != errPausedRetry {
			t.Fatalf("%s retry: %v", name, err)
		}
	}
}

// A pack is paused only once each of its Slots waits on another live
// Download, whether one new pack or one grab per episode.
func TestSlotsMovedOn(t *testing.T) {
	ctx := context.Background()
	w, m := setup(t)
	letChange(t, m)
	first := grabbed(t, w, m)
	old := w.download(t, first)
	if slotsMovedOn(ctx, w.s.Read(), old) {
		t.Fatal("the Slot still waits on the old Download")
	}
	other := w.oldRow(t, 1, "e0d30bf8704c5b4072a4ace55734837786c2ae7e", "downloading")
	w.exec(t, "UPDATE slots SET active_download_id = ?, state = 'downloading' WHERE id = ?", other, w.slotID)
	if !slotsMovedOn(ctx, w.s.Read(), old) {
		t.Fatal("the Slot moved to a live replacement")
	}
	w.exec(t, "UPDATE downloads SET state = 'failed' WHERE id = ?", other)
	if slotsMovedOn(ctx, w.s.Read(), old) {
		t.Fatal("a failed replacement counted as live")
	}
	old.SlotIDs = append(old.SlotIDs, w.slotID+1000)
	w.exec(t, "UPDATE downloads SET state = 'downloading' WHERE id = ?", other)
	if slotsMovedOn(ctx, w.s.Read(), old) {
		t.Fatal("a pack with an episode left behind counted as replaced")
	}
}

// The second episode of a stopped pack must not stay chosen for a torrent that
// will never move.
func TestPausedPackDecisionMovesEverySlot(t *testing.T) {
	ctx := context.Background()
	w, m, d := journalWorld(t)
	var second int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		var sl mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", w.slotID, &sl); err != nil {
			return err
		}
		var it mediafiles.Item
		if err := database.Get(ctx, tx, "items", sl.ItemID, &it); err != nil {
			return err
		}
		it.ID = 0
		if _, err := database.Insert(tx, "items", &it, domain.System); err != nil {
			return err
		}
		sl.ID, sl.ItemID = 0, it.ID
		if _, err := database.Insert(tx, "slots", &sl, domain.System); err != nil {
			return err
		}
		second = sl.ID
		_, err := tx.Exec("UPDATE releases SET verdict = json_object('pick_slot_ids', json_array(?, ?)) WHERE id = ?", w.slotID, second, w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE slots SET state='chosen', chosen_release_id=?", w.relID)
	a, err := m.claimAttempt(ctx, d, w.relID, w.slotID)
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := m.savePausedDecision(ctx, w.slotID, w.relID, a.ID, domain.System); err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	var n int
	if err := w.s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = ? AND id IN (?, ?)", mediafiles.SlotNeedsADecision, w.slotID, second).Scan(&n); err != nil || n != 2 {
		t.Fatalf("slots needing a decision: %d, %v", n, err)
	}
}

// Losing either write must leave a pending attempt for the next pass.
func TestPausedRetryWriteFailure(t *testing.T) {
	for _, tc := range []struct{ table, state string }{
		{"slots", "needs_a_decision"},
		{"downloader_attempts", "resolved"},
	} {
		t.Run(tc.table, func(t *testing.T) {
			ctx := context.Background()
			w, m := retainedPause(t)
			before := w.slot(t)
			steps := len(w.fake.steps)
			w.exec(t, "CREATE TRIGGER fail_write BEFORE UPDATE OF state ON "+tc.table+" WHEN NEW.state='"+tc.state+"' BEGIN SELECT RAISE(ABORT, 'blocked write'); END")
			if err := m.HandleGrab(ctx, grabRun(w, 1)); err == nil || !strings.Contains(err.Error(), "blocked write") {
				t.Fatalf("expected write error, got %v", err)
			}
			a, err := unfinishedAttempt(ctx, w.s.Read(), w.relID, w.slotID)
			sl := w.slot(t)
			if err != nil || a == nil || a.State != "pending" || sl.State != mediafiles.SlotChosen || sl.ActiveDownloadID == nil || before.ActiveDownloadID == nil || *sl.ActiveDownloadID != *before.ActiveDownloadID {
				t.Fatalf("partial write: attempt %v, error %v, slot %+v", a, err, sl)
			}
			w.exec(t, "DROP TRIGGER fail_write")
			w.advance(notArrivedGrace + time.Minute)
			m.settleAttempts(ctx)
			a, err = unfinishedAttempt(ctx, w.s.Read(), w.relID, w.slotID)
			sl = w.slot(t)
			if err != nil || a != nil || sl.ActiveDownloadID != nil || sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil || *sl.LastReason != "not sent: "+errPausedRetry.Error() || len(w.fake.steps) != steps {
				t.Fatalf("recovery: attempt %v, error %v, slot %+v, steps %v", a, err, sl, w.fake.steps)
			}
		})
	}
}

func TestDeadRuleMetadataNeedsNoMetadata(t *testing.T) {
	w, m, id, _ := deadDownload(t, Job{Detail: "stalledDL", Size: 1000, Files: []File{{Name: "a.mkv", Size: 1000}}}, setRule(SettingDeadMetadata, "30"))
	w.advance(2 * time.Hour)
	m.deadRule(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed with metadata known: %v", d.StateReason)
	}
}

func TestDeadRuleCrawling(t *testing.T) {
	const size = 10 << 30
	w, m, id, eng := deadDownload(t, Job{Detail: "downloading", Size: size, Progress: 0.1},
		setRule(SettingCrawlKBps, "100"), setRule(SettingCrawlHours, "1"))
	m.deadRule(context.Background()) // first look: the window starts
	// 50 KB/s for an hour.
	w.advance(time.Hour)
	eng.jobs[0].Progress = 0.1 + float64(50*1024*3600)/size
	m.deadRule(context.Background())
	wantFailedPath(t, w, id, "slower than 100 KB/s", false)
}

func TestDeadRuleCrawlingFastEnoughResets(t *testing.T) {
	const size = 10 << 30
	w, m, id, eng := deadDownload(t, Job{Detail: "downloading", Size: size, Progress: 0.1},
		setRule(SettingCrawlKBps, "100"), setRule(SettingCrawlHours, "1"))
	m.deadRule(context.Background())
	w.advance(time.Hour)
	eng.jobs[0].Progress = 0.1 + float64(500*1024*3600)/size
	m.deadRule(context.Background())
	// Paused time never counts.
	eng.jobs[0].State, eng.jobs[0].Detail = StatePaused, "pausedDL"
	w.advance(5 * time.Hour)
	m.deadRule(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed: %v", d.StateReason)
	}
}

func TestDeadRuleMetadataPausedTimeNeverCounts(t *testing.T) {
	w, m, id, eng := deadDownload(t, Job{Detail: "metaDL"}, setRule(SettingDeadMetadata, "30"))
	// Paused by hand for two hours, then started again.
	eng.jobs[0].State, eng.jobs[0].Detail = StatePaused, "pausedDL"
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.advance(2 * time.Hour)
	eng.jobs[0].State, eng.jobs[0].Detail = StateDownloading, "metaDL"
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.deadRule(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed as soon as it started again: %v", *d.StateReason)
	}
	w.advance(31 * time.Minute)
	m.deadRule(context.Background())
	wantFailedPath(t, w, id, "metadata", false)
}
