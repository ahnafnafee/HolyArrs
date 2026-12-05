package downloads

import (
	"context"
	"testing"
	"time"
)

// guarded is a Manager whose stall clocks pause (as in production) and that fails
// a quiet download after the same ten minutes it stalls it.
func guarded(t *testing.T) (*world, *Manager, int64) {
	w, m := setup(t)
	letChange(t, m)
	m.ClockGuard = true
	m.StallAfter, m.ActAfter = 10*time.Minute, 10*time.Minute
	id := grabbed(t, w, m)
	return w, m, id
}

// tick polls every 30 seconds of the test clock for span.
func tick(t *testing.T, w *world, m *Manager, id int64, span time.Duration, set func(), mayFail ...bool) {
	t.Helper()
	for n := time.Duration(0); n < span; n += 30 * time.Second {
		w.clock = w.clock.Add(30 * time.Second)
		if set != nil {
			set()
		}
		_, _ = m.SyncOnce(context.Background())
		if d := w.download(t, id); d.State == "failed" && len(mayFail) == 0 {
			t.Fatalf("failed after %v: %v", n+30*time.Second, d.StateReason)
		}
	}
}

func quiet(w *world, state string, progress float64) func() {
	return func() {
		w.fake.set(hash, map[string]any{"name": "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "category": "holyarrs", "progress": progress, "state": state})
	}
}

// A torrent that never started, with nobody on it, still fails after ten
// minutes of real, polled time.
func TestStallDeadTorrentStillFailsAfterTenMinutes(t *testing.T) {
	w, m, id := guarded(t)
	dead := quiet(w, "stalledDL", 0)
	dead()
	_, _ = m.SyncOnce(context.Background())
	tick(t, w, m, id, 9*time.Minute, dead)
	tick(t, w, m, id, 90*time.Second, dead, true)
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("a dead torrent after 11 polled minutes: %s %v", d.State, d.StateReason)
	}
}

// A torrent the client is checking never stalls, however long the check takes,
// and its clock starts over once it downloads again.
func TestStallVerifyingNeverStalls(t *testing.T) {
	w, m, id := guarded(t)
	for _, s := range []string{"checkingDL", "checkingResumeData", "moving"} {
		tick(t, w, m, id, 40*time.Minute, quiet(w, s, 0.2))
		if d := w.download(t, id); d.State != "queued" {
			t.Fatalf("%s: %s", s, d.State)
		}
	}
	tick(t, w, m, id, 9*time.Minute, quiet(w, "downloading", 0.2))
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("after the check: %s", d.State)
	}
}

// The computer slept: the gap between two polls does not count, nor does the
// grace after it; the quiet time before it still does.
func TestStallPollGapDoesNotCount(t *testing.T) {
	w, m, id := guarded(t)
	idle := quiet(w, "downloading", 0.2)
	tick(t, w, m, id, 5*time.Minute, idle)
	w.clock = w.clock.Add(3 * time.Hour)
	idle()
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("right after the sleep: %s %v", d.State, d.StateReason)
	}
	tick(t, w, m, id, 14*time.Minute, idle)
	tick(t, w, m, id, 90*time.Second, idle, true)
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("a torrent still quiet long after the sleep: %s", d.State)
	}
}

// The Downloader was unreachable (the computer restarted): failed reads do not
// count, and it gets the grace once it answers again.
func TestStallPausesWhileDownloaderIsDown(t *testing.T) {
	w, m, id := guarded(t)
	idle := quiet(w, "downloading", 0.2)
	tick(t, w, m, id, 2*time.Minute, idle)
	w.fake.refuse = true
	for range 240 { // two hours of failed reads
		w.clock = w.clock.Add(30 * time.Second)
		_, _ = m.SyncOnce(context.Background())
	}
	w.fake.refuse = false
	// The minute health check, not the poll, ends a rest when it answers again.
	m.Forget(1)
	if _, err := m.Check(context.Background(), w.downloader(t, 1)); err != nil {
		t.Fatal(err)
	}
	idle()
	tick(t, w, m, id, 9*time.Minute, idle)
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("just back from the restart: %s %v", d.State, d.StateReason)
	}
	tick(t, w, m, id, 8*time.Minute, idle)
	tick(t, w, m, id, 90*time.Second, idle, true)
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("quiet long after the grace: %s", d.State)
	}
}

// HolyArrs itself was down: its first read starts every clock over.
func TestStallFirstReadAfterStartIsGraced(t *testing.T) {
	w, m, id := guarded(t)
	idle := quiet(w, "downloading", 0.2)
	tick(t, w, m, id, 5*time.Minute, idle)
	m.mu.Lock()
	m.polls = nil // HolyArrs restarted
	m.mu.Unlock()
	w.clock = w.clock.Add(2 * time.Hour)
	idle()
	_, _ = m.SyncOnce(context.Background())
	tick(t, w, m, id, 9*time.Minute, idle)
	if d := w.download(t, id); d.State != "downloading" {
		t.Fatalf("after HolyArrs started: %s", d.State)
	}
	tick(t, w, m, id, 10*time.Minute, idle)
	tick(t, w, m, id, 90*time.Second, idle, true)
	if d := w.download(t, id); d.State != "failed" {
		t.Fatalf("clock never ran again: %s", d.State)
	}
}
