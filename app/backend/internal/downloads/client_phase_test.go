package downloads

import (
	"context"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A client that counts a download in two phases (debrid fetch, then a copy to disk)
// starts again far below the old mark: the row follows it, and the rising copy keeps it alive.
func TestNewClientPhaseFollowsLiveProgress(t *testing.T) {
	w, m := setup(t)
	ctx := context.Background()
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.fake.set(hash, map[string]any{"name": "x", "category": "holyarrs", "progress": 0.99, "state": "downloading"})
	_, _ = m.SyncOnce(ctx)
	w.clock = w.clock.Add(3 * time.Minute)
	w.fake.set(hash, map[string]any{"progress": 0.68, "state": "downloading"})
	_, _ = m.SyncOnce(ctx)
	d := w.download(t, id)
	if d.Progress != 0.68 {
		t.Fatalf("progress %v while the client copies the files, want 0.68", d.Progress)
	}
	// Past the stall window, a copy that keeps rising never stalls; one that stops does.
	w.clock = w.clock.Add(9 * time.Minute)
	w.fake.set(hash, map[string]any{"progress": 0.74})
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "downloading" || d.Progress != 0.74 {
		t.Fatalf("want downloading at 0.74, got %s %v", d.State, d.Progress)
	}
	w.clock = w.clock.Add(11 * time.Minute)
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, id); d.State != "stalled" {
		t.Fatalf("a copy that stopped should stall, got %s", d.State)
	}
}

// Any fall shows the client's number at once, so the page never flips between two values.
func TestProgressFallShowsLiveValue(t *testing.T) {
	w, m := setup(t)
	ctx := context.Background()
	id, _ := m.Grab(ctx, w.slotID, w.relID, domain.System)
	w.fake.set(hash, map[string]any{"name": "x", "category": "holyarrs", "progress": 0.99, "state": "downloading"})
	_, _ = m.SyncOnce(ctx)
	for _, p := range []float64{0.8, 0.79, 0.85} {
		w.clock = w.clock.Add(time.Minute)
		w.fake.set(hash, map[string]any{"progress": p})
		_, _ = m.SyncOnce(ctx)
		if d := w.download(t, id); d.Progress != p {
			t.Fatalf("progress %v, want the client's %v", d.Progress, p)
		}
	}
}
