package sources

import (
	"strconv"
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
	// The failed download, removed by hand: the Slot still names it.
	exec(t, f, `INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url, username, state, removed) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Lab', 'qbittorrent', 'torrent', 'http://127.0.0.1:9', '', 'ok', 0)`)
	exec(t, f, `INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, state, started_by)
		VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', (SELECT max(id) FROM downloaders), ?, 'x', 0.5, 'cleaned', '{}')`, "["+strconv.FormatInt(f.slotID, 10)+"]")
	exec(t, f, "UPDATE slots SET state = 'failed', active_download_id = (SELECT max(id) FROM downloads) WHERE id = ?", f.slotID)
	j = runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	sl := slotState(t, f)
	if j.State != "done" || sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil {
		t.Fatalf("want needs a decision, got %s (%v)", sl.State, sl.LastReason)
	}
	// The decision lets the ended download go, so the clean-up of Review rows on ended downloads leaves it.
	if sl.ActiveDownloadID != nil {
		t.Fatalf("decision still tied to download %d", *sl.ActiveDownloadID)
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

// A present file that cannot be scored is still a copy: a search that finds
// nothing keeps it out of Missing (#1744), after a failed download too.
func TestSearch_NothingFoundKeepsUnscoredCopy(t *testing.T) {
	for _, tc := range []struct{ from, setting string }{{"wanted", "ask"}, {"failed", "ask"}, {"failed", "wait"}} {
		lf := &liveFeed{}
		lf.set(feedOf())
		f := seed(t, lf.url(t))
		setSetting(t, f, SettingFailedNothingPasses, tc.setting)
		var ver int64
		if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&ver); err != nil {
			t.Fatal(err)
		}
		addFile(t, showFix{fixture: f, verID: ver}, f.slotID, "holiday clip")
		exec(t, f, "UPDATE slots SET state = ? WHERE id = ?", tc.from, f.slotID)
		j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
		if st := slotState(t, f).State; j.State != "done" || st != mediafiles.SlotBetterWanted {
			t.Errorf("from %s (%s): job %s, slot %s, want better_wanted", tc.from, tc.setting, j.State, st)
		}
	}
}
