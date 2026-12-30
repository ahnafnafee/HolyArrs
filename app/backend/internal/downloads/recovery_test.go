package downloads

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// recoveryWorld is a world whose Manager sends a Slot's Release again by
// choosing it, as the Searcher does, and counts how often that happens.
func recoveryWorld(t *testing.T) (*world, *Manager, *int) {
	t.Helper()
	w, m := setup(t)
	sent := 0
	m.Resend = func(ctx context.Context, slotID, releaseID int64) error {
		sent++
		return w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE slots SET state = 'chosen', chosen_release_id = ? WHERE id = ?", releaseID, slotID)
			return err
		})
	}
	// The first look after a start finds nothing to do, as in a healthy install.
	m.resendAfterRecovery(context.Background())
	w.advance(time.Hour)
	return w, m, &sent
}

// failSend rests the Downloader and runs the grab to its last try, so the Slot
// goes back to wanted with a "not sent" reason, and records the failed grab Job.
func failSend(t *testing.T, w *world, m *Manager) {
	t.Helper()
	ctx := context.Background()
	until := database.FormatTime(w.now().Add(10 * time.Minute))
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE downloaders SET backoff_until = ?, fail_count = 5, state = 'unreachable' WHERE id = 1", until); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE slots SET state = 'chosen', chosen_release_id = ? WHERE id = ?", w.relID, w.slotID); err != nil {
			return err
		}
		now := database.FormatTime(w.now())
		_, err := tx.Exec(`INSERT INTO jobs(kind, state, subject, params, attempt, max_attempts, run_after, asked_by, created_at, created_by, updated_at, updated_by)
			VALUES('grab', 'failed', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), 5, 5, ?, 'system', ?, 'system', ?, 'system')`,
			w.slotID, w.relID, now, now, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	run := &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 5, MaxAttempts: 5}}
	if err := m.HandleGrab(ctx, run); err == nil {
		t.Fatal("a send to a resting Downloader should fail")
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotWanted || sl.LastReason == nil || !strings.HasPrefix(*sl.LastReason, "not sent") {
		t.Fatalf("slot %s (%v)", sl.State, sl.LastReason)
	}
}

// recover makes the Downloader answer again, the way a good call does.
func recoverDownloader(t *testing.T, w *world, m *Manager) {
	t.Helper()
	var d domain.Downloader
	if err := database.Get(context.Background(), w.s.Read(), "downloaders", 1, &d); err != nil {
		t.Fatal(err)
	}
	m.downloaderOK(context.Background(), d)
}

func recoveryLines(t *testing.T, w *world) []string {
	t.Helper()
	evs, _, err := w.s.Events(context.Background(), database.EventFilter{SlotIDs: []int64{w.slotID}, Kinds: []string{recoveryEventKind}})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		out = append(out, e.Summary)
	}
	return out
}

// A Release that waits for its Source's picks limit was not sent, so History does not say it was.
func TestRecoverySaysNothingSentWhenItWaits(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	failSend(t, w, m)
	asked := 0
	m.Resend = func(context.Context, int64, int64) error { asked++; return sources.ErrHeldForRoom }
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(context.Background())
	if got := recoveryLines(t, w); asked != 1 || len(got) != 0 {
		t.Fatalf("asked %d, History %q", asked, got)
	}
}

// A send lost while the Downloader rested is sent again, once, when it answers.
func TestRecoverySendsAliveReleaseAgainOnce(t *testing.T) {
	w, m, sent := recoveryWorld(t)
	ctx := context.Background()
	failSend(t, w, m)
	m.resendAfterRecovery(ctx)
	if *sent != 0 {
		t.Fatal("sent again while the Downloader still rests")
	}
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	m.resendAfterRecovery(ctx)
	if *sent != 1 {
		t.Fatalf("sent again %d times, want once", *sent)
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotChosen {
		t.Fatalf("slot %s", sl.State)
	}
	if got := recoveryLines(t, w); len(got) != 1 || !strings.Contains(got[0], "again after Lab qBittorrent recovered") {
		t.Fatalf("History %q", got)
	}
	if len(w.failedSlots) != 0 {
		t.Fatalf("a live Release was searched again: %v", w.failedSlots)
	}
}

// A Release with no seeders is not sent again; the Slot is searched again.
func TestRecoveryPicksAgainWhenReleaseIsDead(t *testing.T) {
	w, m, sent := recoveryWorld(t)
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE releases SET seeders = 0 WHERE id = ?", w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	failSend(t, w, m)
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	m.resendAfterRecovery(ctx)
	if *sent != 0 || len(w.failedSlots) != 1 || w.failedSlots[0] != w.slotID {
		t.Fatalf("sent again %d, searched again %v", *sent, w.failedSlots)
	}
	if got := recoveryLines(t, w); len(got) != 1 || !strings.Contains(got[0], "Picked again after Lab qBittorrent recovered") {
		t.Fatalf("History %q", got)
	}
}

// A choice whose send may have been accepted stays chosen for a person, and a
// Downloader that never rested sets off nothing.
func TestRecoveryLeavesUncertainChoiceAlone(t *testing.T) {
	w, m, sent := recoveryWorld(t)
	ctx := context.Background()
	failSend(t, w, m)
	// An uncertain send never frees its Slot: it stays chosen with its failed Job.
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'chosen', chosen_release_id = ?, last_reason = 'sent, outcome unknown' WHERE id = ?", w.relID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if *sent != 0 || len(w.failedSlots) != 0 || w.slot(t).State != mediafiles.SlotChosen {
		t.Fatalf("an uncertain choice was touched: sent %d, searched %v, %s", *sent, w.failedSlots, w.slot(t).State)
	}
}

// A Downloader that drops out and returns again inside the window starts one
// pass; the next one waits for the window to end.
func TestRecoveryFlappingGivesOnePassPerWindow(t *testing.T) {
	w, m, sent := recoveryWorld(t)
	ctx := context.Background()
	failSend(t, w, m)
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if *sent != 1 {
		t.Fatalf("first pass sent %d", *sent)
	}
	// It fails again and returns again, within the window. The same Release was
	// just sent, so the later pass would pick again, but not yet.
	failSend(t, w, m)
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if *sent != 1 || len(w.failedSlots) != 0 {
		t.Fatalf("a second pass ran inside the window: sent %d, searched %v", *sent, w.failedSlots)
	}
	w.advance(recoveryWindow)
	m.resendAfterRecovery(ctx)
	if *sent != 1 || len(w.failedSlots) != 1 {
		t.Fatalf("after the window: sent %d, searched %v (a Release that failed again is not sent a third time)", *sent, w.failedSlots)
	}
}

// A pass handles a batch each minute, so a long list is spread out, and the
// Slots already handled are not handled again.
func TestRecoveryPassIsSpreadOut(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	ctx := context.Background()
	failSend(t, w, m)
	extra := recoveryBatch + 4
	var extraIDs []int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < extra; i++ {
			var it, ver int64
			if err := tx.QueryRow("SELECT item_id, version_id FROM slots WHERE id = ?", w.slotID).Scan(&it, &ver); err != nil {
				return err
			}
			// Each extra Slot is its own copy of the same movie; the unique pair is
			// kept apart by a new Version.
			r, err := tx.Exec(`INSERT INTO versions(created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
				SELECT created_at, created_by, updated_at, updated_by, title_id, label || ?, pick_rules_id, library_folder_id, folder_name || ?, 0 FROM versions WHERE id = ?`, i, i, ver)
			if err != nil {
				return err
			}
			vid, _ := r.LastInsertId()
			s, err := tx.Exec(`INSERT INTO slots(created_at, created_by, updated_at, updated_by, item_id, version_id, state, last_reason)
				SELECT created_at, created_by, updated_at, updated_by, item_id, ?, 'wanted', last_reason FROM slots WHERE id = ?`, vid, w.slotID)
			if err != nil {
				return err
			}
			sid, _ := s.LastInsertId()
			if _, err := tx.Exec(`INSERT INTO jobs(kind, state, subject, params, attempt, max_attempts, run_after, asked_by, created_at, created_by, updated_at, updated_by)
				SELECT kind, state, json_object('type', 'slot', 'id', ?), params, attempt, max_attempts, run_after, asked_by, created_at, created_by, updated_at, updated_by FROM jobs WHERE json_extract(subject, '$.id') = ? LIMIT 1`, sid, w.slotID); err != nil {
				return err
			}
			extraIDs = append(extraIDs, sid)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Each lost the same send, so each has its own "not sent" line.
	for _, sid := range extraIDs {
		m.notSentEvent(ctx, sid, w.relID, "the Downloader did not answer", domain.System)
	}
	// Every extra Slot sends the world's Release, which the fake sends back as chosen.
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	counts := func() (chosen int) {
		if err := w.s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = 'chosen'").Scan(&chosen); err != nil {
			t.Fatal(err)
		}
		return chosen
	}
	m.resendAfterRecovery(ctx)
	if got := counts(); got != recoveryBatch {
		t.Fatalf("first minute handled %d, want %d", got, recoveryBatch)
	}
	m.resendAfterRecovery(ctx)
	if got := counts(); got != extra+1 {
		t.Fatalf("second minute: %d handled, want all %d", got, extra+1)
	}
}

// A Download that was never taken, or has ended, stops holding its Slot, both
// when the grab gives up and on a pass for a Slot left holding one.
func TestRecoveryUntiesSlotFromEndedDownload(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	ctx := context.Background()
	var dlID int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		dl := &domain.Download{DownloaderID: 1, ReleaseID: &w.relID, SlotIDs: []int64{w.slotID}, ExternalID: "olddead", State: "failed",
			FilesSeen: []domain.SeenFile{}, SavePath: m.SavePath, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", dl, domain.System); err != nil {
			return err
		}
		dlID = dl.ID
		_, err := tx.Exec("UPDATE slots SET active_download_id = ? WHERE id = ?", dlID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	failSend(t, w, m)
	if sl := w.slot(t); sl.ActiveDownloadID != nil {
		t.Fatalf("the grab giving up left the Slot on Download %d", *sl.ActiveDownloadID)
	}
	// A Slot freed by an older version still holds it; the pass lets it go.
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET active_download_id = ? WHERE id = ?", dlID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if sl := w.slot(t); sl.ActiveDownloadID != nil {
		t.Fatalf("the pass left the Slot on Download %d", *sl.ActiveDownloadID)
	}
}

// A Download still being followed keeps its Slot.
func TestRecoveryKeepsSlotOfLiveDownload(t *testing.T) {
	w, m, _ := recoveryWorld(t)
	ctx := context.Background()
	failSend(t, w, m)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		dl := &domain.Download{DownloaderID: 1, ReleaseID: &w.relID, SlotIDs: []int64{w.slotID}, ExternalID: "stilllive", State: "downloading",
			FilesSeen: []domain.SeenFile{}, SavePath: m.SavePath, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", dl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET active_download_id = ? WHERE id = ?", dl.ID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.advance(11 * time.Minute)
	recoverDownloader(t, w, m)
	m.resendAfterRecovery(ctx)
	if sl := w.slot(t); sl.ActiveDownloadID == nil {
		t.Fatal("a live Download was let go")
	}
}
