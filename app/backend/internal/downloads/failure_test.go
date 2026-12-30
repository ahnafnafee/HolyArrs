package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func TestDownloaderFailureTurnsDownRemovesAndSearches(t *testing.T) {
	w, m := setup(t)
	clientSaysFailed(m)
	id := grabbed(t, w, m)
	if n, _ := m.SyncOnce(context.Background()); n != 0 {
		t.Fatalf("still active: %d", n)
	}
	wantFailedPath(t, w, id, "the Downloader says", false)
	if len(w.fake.deleted) != 1 || w.fake.deleted[0] != hash+"|false" {
		t.Fatalf("a client-caused failure must leave the files: deleted %v", w.fake.deleted)
	}
	_, _ = m.SyncOnce(context.Background())
	if len(w.failedSlots) != 1 {
		t.Fatal("failed twice")
	}
}

func TestFailedKeptInTheDownloaderWhenSettingOff(t *testing.T) {
	w, m := setup(t)
	w.setting(t, SettingRemoveFailed, "false")
	id := grabbed(t, w, m)
	clientSaysFailed(m)
	_, _ = m.SyncOnce(context.Background())
	wantFailedPath(t, w, id, "the Downloader says", false)
	if len(w.fake.deleted) != 0 {
		t.Fatalf("kept in the Downloader with the setting off: deleted %v", w.fake.deleted)
	}
}

func TestDangerousFilesFailTheDownload(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"progress": 1.0, "state": "stalledUP"})
	w.fake.files[hash] = []map[string]any{{"name": "Dune/Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS.mkv.exe", "size": 100}, {"name": "Dune/readme.txt", "size": 1}}
	_, _ = m.SyncOnce(context.Background())
	wantFailedPath(t, w, id, "dangerous files: Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS.mkv.exe", true)
	if len(w.finshed) != 0 {
		t.Fatal("a dangerous Download was imported")
	}
}

// Programs and fake files always fail a download; the old switch no longer turns that off.
func TestDangerousFilesFailEvenWithOldSettingOff(t *testing.T) {
	w, m := setup(t)
	w.setting(t, SettingFailDangerous, "false")
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"progress": 1.0, "state": "stalledUP"})
	w.fake.files[hash] = []map[string]any{{"name": "setup.exe", "size": 100}}
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("want failed with the old setting off, got %s", d.State)
	}
}

func TestMarkFailedByHand(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	if err := m.MarkFailed(context.Background(), id, domain.Actor{Kind: "user", ID: 1}, "luis"); err != nil {
		t.Fatal(err)
	}
	wantFailedPath(t, w, id, "marked failed by luis", true)
	if err := m.MarkFailed(context.Background(), id, domain.Actor{Kind: "user", ID: 1}, "luis"); !errors.Is(err, ErrNotActive) {
		t.Fatalf("second mark: %v", err)
	}
	var n int
	_ = w.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = 'download_failed' AND download_id = ?", id).Scan(&n)
	if n != 1 {
		t.Fatalf("%d failure events", n)
	}
}

func TestMarkFailedWhileStalled(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	w.clock = w.clock.Add(11 * time.Minute)
	_, _ = m.SyncOnce(context.Background())
	if w.slot(t).State != mediafiles.SlotStalled {
		t.Fatalf("slot %s", w.slot(t).State)
	}
	if err := m.MarkFailed(context.Background(), id, domain.System, ""); err != nil {
		t.Fatal(err)
	}
	wantFailedPath(t, w, id, "marked failed", true)
}

func TestStalledThenActedOn(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	m.StallAfter, m.ActAfter = 0, 0
	id := grabbed(t, w, m)
	ctx := context.Background()
	w.clock = w.clock.Add(5*time.Hour + 59*time.Minute)
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("stalled too early: %s", d.State)
	}
	w.clock = w.clock.Add(time.Minute)
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "stalled" || *d.StateReason != "no progress for 6 hours" {
		t.Fatalf("want stalled after 6 hours, got %s %v", d.State, d.StateReason)
	}
	m2 := &Manager{Store: w.s, Now: w.now, OnFailed: m.OnFailed, Sleep: m.Sleep}
	w.clock = w.clock.Add(17*time.Hour + 59*time.Minute)
	_, _ = m2.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "stalled" {
		t.Fatalf("acted too early: %s", d.State)
	}
	w.clock = w.clock.Add(time.Minute)
	_, _ = m2.SyncOnce(ctx)
	wantStallRetry(t, w, id, "no progress for 24 hours")
}

func TestStallTimesComeFromSettings(t *testing.T) {
	w, m := setup(t)
	m.StallAfter, m.ActAfter = 0, 0
	w.setting(t, SettingStallAfter, "1")
	w.setting(t, SettingActAfter, "2")
	id := grabbed(t, w, m)
	w.clock = w.clock.Add(time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "stalled" {
		t.Fatalf("want stalled after 1 hour, got %s", d.State)
	}
	w.clock = w.clock.Add(time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("want failed after 2 hours, got %s", d.State)
	}
}

func TestQueuedPausedAndFullProgressNeverStall(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	ctx := context.Background()
	for _, c := range []struct {
		state    string
		progress float64
		want     string
	}{{"queuedDL", 0.2, "queued"}, {"pausedDL", 0.2, "paused"}, {"downloading", 1.0, "downloading"}} {
		w.fake.set(hash, map[string]any{"state": c.state, "progress": c.progress})
		w.clock = w.clock.Add(48 * time.Hour)
		_, _ = m.SyncOnce(ctx)
		if d := w.download(t, id); d.State != c.want {
			t.Fatalf("%s at %.1f: got %s, want %s", c.state, c.progress, d.State, c.want)
		}
	}
}

func TestTimeWaitingOrPausedNeverCounts(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	ctx := context.Background()
	w.fake.set(hash, map[string]any{"state": "pausedDL"})
	_, _ = m.SyncOnce(ctx)
	w.clock = w.clock.Add(48 * time.Hour)
	_, _ = m.SyncOnce(ctx)
	w.fake.set(hash, map[string]any{"state": "downloading"})
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("after a long pause: %s", d.State)
	}
	w.clock = w.clock.Add(11 * time.Minute)
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "stalled" {
		t.Fatalf("no progress after resuming: %s", d.State)
	}
}

func TestProgressGoingBackDoesNotResetTheTimer(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	before := w.download(t, id).ProgressAt
	w.clock = w.clock.Add(5 * time.Minute)
	w.fake.set(hash, map[string]any{"progress": 0.1})
	_, _ = m.SyncOnce(context.Background())
	d := w.download(t, id)
	if d.Progress != 0.1 || !d.ProgressAt.Equal(*before) {
		t.Fatalf("progress %.2f at %v (was %v)", d.Progress, d.ProgressAt, before)
	}
}

func TestVanishedIsReplaced(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	w.fake.drop(hash)
	for range missedSyncs {
		w.advance(missWindow)
		_, _ = m.SyncOnce(context.Background())
	}
	d := w.download(t, id)
	if d.State != "vanished" || !strings.Contains(*d.StateReason, "removed outside HolyArrs") {
		t.Fatalf("download %s %v", d.State, d.StateReason)
	}
	if w.release(t).State != "turned_down" || w.slot(t).State != mediafiles.SlotFailed || len(w.failedSlots) != 1 || len(w.fake.deleted) != 0 {
		t.Fatalf("release %s slot %s searched %v deleted %v", w.release(t).State, w.slot(t).State, w.failedSlots, w.fake.deleted)
	}
}

func TestVanishedNeedsADecisionWhenSettingOff(t *testing.T) {
	w, m := setup(t)
	w.setting(t, SettingReplaceVanished, "false")
	id := grabbed(t, w, m)
	w.fake.drop(hash)
	for range missedSyncs {
		w.advance(missWindow)
		_, _ = m.SyncOnce(context.Background())
	}
	if d := w.download(t, id); d.State != "vanished" {
		t.Fatalf("download %s", d.State)
	}
	if w.release(t).State == "turned_down" || w.slot(t).State != mediafiles.SlotNeedsADecision || len(w.failedSlots) != 0 {
		t.Fatalf("release %s slot %s searched %v", w.release(t).State, w.slot(t).State, w.failedSlots)
	}
}

func TestReadFinishedFolderAndFile(t *testing.T) {
	dir := t.TempDir()
	job := filepath.Join(dir, "Job.Name")
	if err := os.MkdirAll(filepath.Join(job, "Sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(job, "movie.mkv"), make([]byte, 10), 0o644)
	_ = os.WriteFile(filepath.Join(job, "Sub", "movie.srt"), make([]byte, 3), 0o644)
	pm := []domain.PathMap{{Theirs: "/dl", Ours: dir}}
	save, files := readFinished(Job{ContentPath: "/dl/Job.Name"}, pm, "")
	if save != "/dl" || len(files) != 2 || files[0].Name != "Job.Name/Sub/movie.srt" && files[1].Name != "Job.Name/Sub/movie.srt" {
		t.Fatalf("folder: %s %+v", save, files)
	}
	save, files = readFinished(Job{ContentPath: "/dl/Job.Name/movie.mkv"}, pm, "")
	if save != "/dl/Job.Name" || len(files) != 1 || files[0].Name != "movie.mkv" || files[0].Size != 10 {
		t.Fatalf("file: %s %+v", save, files)
	}
	save, files = readFinished(Job{ContentPath: "/far/Away/x.mkv", Size: 7}, nil, "")
	if save != "/far/Away" || len(files) != 1 || files[0].Size != 7 {
		t.Fatalf("unreadable: %s %+v", save, files)
	}
}

// A rejected Usenet job goes at once with its files; a torrent waits for its
// seeding goal (TestRefusedTorrentSeedsBeforeRemoval).
func TestDiscardAfterRejectedImport(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	w.exec(t, "UPDATE downloaders SET protocol = 'usenet'")
	addImport(t, w, id, "rejected", "[]")
	if err := m.Discard(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(w.fake.deleted) != 1 || w.fake.deleted[0] != hash+"|true" {
		t.Fatalf("deleted %v", w.fake.deleted)
	}
	w.setting(t, SettingRemoveFailed, "false")
	_ = m.Discard(context.Background(), id)
	if len(w.fake.deleted) != 1 {
		t.Fatal("removed with the setting off")
	}
}

func (w *world) release(t *testing.T) domain.Release {
	t.Helper()
	var r domain.Release
	if err := database.Get(context.Background(), w.s.Read(), "releases", w.relID, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (w *world) setting(t *testing.T, key, value string) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE settings SET value = ? WHERE grp = 'links' AND key = ?", value, key)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func grabbed(t *testing.T, w *world, m *Manager) int64 {
	t.Helper()
	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.fake.set(hash, map[string]any{"name": "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "category": "holyarrs", "progress": 0.2, "state": "downloading"})
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	return id
}

func wantFailedPath(t *testing.T, w *world, id int64, reason string, removed bool) {
	t.Helper()
	d := w.download(t, id)
	if d.State != "failed" || d.StateReason == nil || !strings.Contains(*d.StateReason, reason) {
		t.Fatalf("download %s %v, want failed with %q", d.State, d.StateReason, reason)
	}
	if r := w.release(t); r.State != "turned_down" || !strings.Contains(r.Verdict["turned_down_reason"].(string), reason) {
		t.Fatalf("release %s %v", r.State, r.Verdict)
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotFailed {
		t.Fatalf("slot %s", sl.State)
	}
	if len(w.failedSlots) != 1 || w.failedSlots[0] != w.slotID {
		t.Fatalf("searched again: %v", w.failedSlots)
	}
	gone := len(w.fake.deleted) == 1 && w.fake.deleted[0] == hash+"|true"
	if gone != removed {
		t.Fatalf("removed from the Downloader: %v (deleted %v)", gone, w.fake.deleted)
	}
}

func letChange(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Store.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET writable = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// With no save root and no path pair the owner set up, the disk is never read,
// even where the Downloader says the job is: only its own name and size are used.
func TestReadFinishedWithNoRootNeverReadsTheDisk(t *testing.T) {
	dir := t.TempDir()
	job := filepath.Join(dir, "complete", "Landman.S02E08.720p.BluRay.x264-GREASE")
	if err := os.MkdirAll(job, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(job, "Landman.S02E08.720p.BluRay.x264-GREASE.mkv"), make([]byte, 5), 0o644)
	if _, files := readFinished(Job{ContentPath: job, SavePath: filepath.Dir(job)}, nil, ""); len(files) != 0 {
		t.Fatalf("read the disk with no root set up: %+v", files)
	}
}

// wantStallRetry checks a stall failure: the download fails and the Slot
// is searched again, but the Release is not turned down and the torrent leaves
// the Downloader with its files kept, so the same Release can resume later.
func wantStallRetry(t *testing.T, w *world, id int64, reason string) {
	t.Helper()
	d := w.download(t, id)
	if d.State != "failed" || d.StateReason == nil || !strings.Contains(*d.StateReason, reason) {
		t.Fatalf("download %s %v, want failed with %q", d.State, d.StateReason, reason)
	}
	if r := w.release(t); r.State == "turned_down" {
		t.Fatalf("stall turned the Release down: %v", r.Verdict)
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotFailed {
		t.Fatalf("slot %s", sl.State)
	}
	if len(w.failedSlots) != 1 || w.failedSlots[0] != w.slotID {
		t.Fatalf("searched again: %v", w.failedSlots)
	}
	if len(w.fake.deleted) != 1 || w.fake.deleted[0] != hash+"|false" {
		t.Fatalf("want removed with files kept, deleted %v", w.fake.deleted)
	}
}

// Only a stall keeps the Release and the files; other automatic failures still
// turn it down and delete.
func TestStallKeepsReleaseOthersDoNot(t *testing.T) {
	for _, tc := range []struct {
		reason          string
		stalled, delete bool
	}{
		{"no progress for 1 hour", true, false},
		{"no progress for 24 hours", true, false},
		{"dangerous files: x.js", false, true},
		{clientSaysPrefix + "disk full", false, false},
		{"marked failed", false, true},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			w, m := setup(t)
			letChange(t, m)
			id := grabbed(t, w, m)
			d := w.download(t, id)
			next := d
			next.State, next.StateReason = "failed", &tc.reason
			dr := w.downloader(t, d.DownloaderID)
			m.failed(context.Background(), dr, d, next, m.settings(context.Background()), domain.System)
			if got := w.release(t).State == "turned_down"; got == tc.stalled {
				t.Fatalf("turned down %v for %q", got, tc.reason)
			}
			if want := hash + "|" + fmt.Sprint(tc.delete); len(w.fake.deleted) != 1 || w.fake.deleted[0] != want {
				t.Fatalf("deleted %v, want %s", w.fake.deleted, want)
			}
			var ev string
			_ = w.s.ReadEvents().QueryRow("SELECT summary FROM events WHERE kind = 'download_failed' AND download_id = ? ORDER BY id DESC LIMIT 1", id).Scan(&ev)
			if tc.stalled != strings.Contains(ev, "VPN may be offline") {
				t.Fatalf("event %q", ev)
			}
		})
	}
}

func TestUsenetClientFailureDeletesFiles(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reason       string
		removeFailed bool
		wantDeleted  []string
	}{
		{
			name:         "client failure deletes incomplete files",
			reason:       clientSaysPrefix + "Repair failed, not enough repair blocks",
			removeFailed: true,
			wantDeleted:  []string{"queue:" + sabBad + ":1", "history:" + sabBad + ":1"},
		},
		{
			name:         "stall keeps files",
			reason:       "no progress for 1 hour",
			removeFailed: true,
			wantDeleted:  []string{"queue:" + sabBad + ":0", "history:" + sabBad + ":0"},
		},
		{
			name:         "remove failed off skips client delete",
			reason:       clientSaysPrefix + "Repair failed, not enough repair blocks",
			removeFailed: false,
			wantDeleted:  nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := setup(t)
			if !tc.removeFailed {
				w.setting(t, SettingRemoveFailed, "false")
			}
			f := &fakeSab{}
			sabURL := startSab(t, f)
			m.Engine = func(dr domain.Downloader) (Engine, error) {
				if dr.Adapter == "sabnzbd" {
					return NewSabnzbd(sabURL, sabKey, nil), nil
				}
				return nil, fmt.Errorf("unexpected adapter %q", dr.Adapter)
			}
			drID := w.addDownloader(t, &domain.Downloader{
				Name: "Lab SABnzbd", Adapter: "sabnzbd", Protocol: "usenet",
				URL: sabURL, Category: "holyarrs", Priority: 1, AfterImport: "leave",
				State: "ok", AllowLocal: true,
			})
			dr := w.downloader(t, drID)
			d := domain.Download{
				ID:           1,
				DownloaderID: drID,
				ExternalID:   sabBad,
				ReleaseID:    ptr(w.relID),
				SlotIDs:      []int64{w.slotID},
				State:        "downloading",
			}
			var dlID int64
			if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				var err error
				dlID, err = database.Insert(tx, "downloads", &d, domain.System)
				if err != nil {
					return err
				}
				_, err = tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", dlID, w.slotID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			d.ID = dlID
			next := d
			next.State, next.StateReason = "failed", &tc.reason
			if !m.failed(context.Background(), dr, d, next, m.settings(context.Background()), domain.System) {
				t.Fatal("failed returned false")
			}
			f.mu.Lock()
			got := append([]string(nil), f.deleted...)
			f.mu.Unlock()
			if len(got) != len(tc.wantDeleted) {
				t.Fatalf("deleted %v, want %v", got, tc.wantDeleted)
			}
			for i := range tc.wantDeleted {
				if got[i] != tc.wantDeleted[i] {
					t.Fatalf("deleted %v, want %v", got, tc.wantDeleted)
				}
			}
		})
	}
}

// NZBGet gets the history command that also clears the failed job's folder.
func TestUsenetClientFailureDeletesNZBGetFiles(t *testing.T) {
	w, m := setup(t)
	f, base := startNZBGet(t)
	n := NewNZBGet(base, f.user, f.pass, nil)
	ext, err := n.Add(context.Background(), ownSource(AddRequest{URL: nzbSource(t), Name: "bad", Category: "holyarrs", OperationKey: "bad", AllowLocal: true}))
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	h := f.groups[0]
	f.groups = nil
	h["NZBID"], h["Status"] = 909, "FAILURE/PAR"
	f.history = []map[string]any{h}
	f.mu.Unlock()
	m.Engine = func(domain.Downloader) (Engine, error) { return NewNZBGet(base, f.user, f.pass, nil), nil }
	drID := w.addDownloader(t, &domain.Downloader{
		Name: "Lab NZBGet", Adapter: "nzbget", Protocol: "usenet",
		URL: base, Category: "holyarrs", Priority: 1, AfterImport: "leave",
		State: "ok", AllowLocal: true,
	})
	dr := w.downloader(t, drID)
	d := domain.Download{DownloaderID: drID, ExternalID: ext, ReleaseID: ptr(w.relID), SlotIDs: []int64{w.slotID}, State: "downloading"}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var err error
		d.ID, err = database.Insert(tx, "downloads", &d, domain.System)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", d.ID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	reason := clientSaysPrefix + "Par repair failed"
	next := d
	next.State, next.StateReason = "failed", &reason
	if !m.failed(context.Background(), dr, d, next, m.settings(context.Background()), domain.System) {
		t.Fatal("failed returned false")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.edits) != 1 || f.edits[0] != "HistoryFinalDelete" {
		t.Fatalf("edits %v, want [HistoryFinalDelete]", f.edits)
	}
}

// A Usenet Downloader that cannot delete files still drops the failed job, keeping them.
func TestUsenetClientFailureFallsBackToKeepFiles(t *testing.T) {
	w, m := setup(t)
	c := &noDeleteClient{}
	m.Engine = func(domain.Downloader) (Engine, error) { return c, nil }
	drID := w.addDownloader(t, &domain.Downloader{
		Name: "Lab Usenet plugin", Adapter: "sabnzbd", Protocol: "usenet",
		URL: "http://127.0.0.1:1", Category: "holyarrs", Priority: 1, AfterImport: "leave",
		State: "ok", AllowLocal: true,
	})
	dr := w.downloader(t, drID)
	d := domain.Download{DownloaderID: drID, ExternalID: sabBad, ReleaseID: ptr(w.relID), SlotIDs: []int64{w.slotID}, State: "downloading"}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var err error
		d.ID, err = database.Insert(tx, "downloads", &d, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	reason := clientSaysPrefix + "Repair failed"
	next := d
	next.State, next.StateReason = "failed", &reason
	m.failed(context.Background(), dr, d, next, m.settings(context.Background()), domain.System)
	if got := c.calls(); len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("removes %v, want [true false]", got)
	}
	if n := countEvents(t, w, "download_not_removed", d.ID); n != 0 {
		t.Fatalf("%d not-removed lines", n)
	}
}

// A person turned the Release down while it was downloading. When the download
// then fails, their reason stays, so its name stays refused on every protocol.
func TestFailureKeepsAPersonsTurnDown(t *testing.T) {
	for reason, want := range map[string]string{"wrong movie": "wrong movie", "": "the download failed: marked failed"} {
		w, m := setup(t)
		letChange(t, m)
		id := grabbed(t, w, m)
		rel := *w.download(t, id).ReleaseID
		if reason != "" {
			sr := &sources.Searcher{Store: w.s}
			if err := sr.TurnDown(context.Background(), rel, reason, domain.Actor{Kind: "user", ID: 1}); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.MarkFailed(context.Background(), id, domain.System, ""); err != nil {
			t.Fatal(err)
		}
		var state, got string
		if err := w.s.Read().QueryRow("SELECT state, json_extract(verdict, '$.turned_down_reason') FROM releases WHERE id = ?", rel).Scan(&state, &got); err != nil {
			t.Fatal(err)
		}
		if state != "turned_down" || got != want {
			t.Errorf("turned down for %q, then failed: %s %q, want %q", reason, state, got, want)
		}
	}
}
