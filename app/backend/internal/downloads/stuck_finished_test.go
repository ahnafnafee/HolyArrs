package downloads

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestDownloaderStuckAfterAFinish(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	ago := func(h float64) time.Time { return now.Add(-time.Duration(h * float64(time.Hour))) }
	for _, c := range []struct {
		name     string
		a, b     float64 // hours since each one moved
		finished time.Time
		want     bool
	}{
		{"nothing finished", 7, 7, time.Time{}, true},
		{"finished before they stopped", 7, 7, ago(8), true},
		{"the connection died right after a finish", 7, 7, ago(6.9), true},
		{"finished while they stood still", 7, 7, ago(1), false},
		{"finished just under half of Stalled after in", 7, 7, ago(4.1), true},
		{"finished half of Stalled after in", 7, 7, ago(4), false},
		{"finished just over half of Stalled after in", 7, 7, ago(3.9), false},
		{"only one of them was dead by then", 30, 7, ago(6.9), false},
	} {
		a, b := ago(c.a), ago(c.b)
		list := []domain.Download{
			{ExternalID: "a", State: "stalled", Progress: 0.8, ProgressAt: &a},
			{ExternalID: "b", State: "stalled", Progress: 0.2, ProgressAt: &b},
		}
		have := map[string]Job{"a": {State: StateDownloading, Progress: 0.8}, "b": {State: StateDownloading, Progress: 0.2}}
		if got := downloaderStuck(list, have, 6*time.Hour, c.finished, now); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Two torrents that lost their sharers partway held every stall clock while
// other downloads on the same Downloader kept finishing.
func TestDeadStartedTorrentsGiveUpWhileOthersFinish(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	m.StallAfter, m.ActAfter = 0, 0
	id := grabbed(t, w, m)
	ctx := context.Background()
	add := func(hash, state string, progress float64) int64 {
		t.Helper()
		var row int64
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			d := w.download(t, id)
			d.ID, d.ExternalID, d.ReleaseID, d.SlotIDs, d.State, d.ProgressAt = 0, hash, nil, []int64{}, "downloading", &w.clock
			_, err := database.Insert(tx, "downloads", &d, domain.System)
			row = d.ID
			return err
		}); err != nil {
			t.Fatal(err)
		}
		w.fake.set(hash, map[string]any{"name": "Other.Movie.2020.1080p", "category": "holyarrs", "progress": progress, "state": state})
		return row
	}
	dead := add("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "stalledDL", 0.3)
	_, _ = m.SyncOnce(ctx)
	// Nothing finishes for two days: held, as for a dead connection.
	for range 24 {
		w.clock = w.clock.Add(2 * time.Hour)
		_, _ = m.SyncOnce(ctx)
	}
	if d := w.download(t, id); d.State != "stalled" || d.StateReason == nil || *d.StateReason != StuckReason {
		t.Fatalf("before any finish: %s %v, want held as stuck", d.State, d.StateReason)
	}
	// Another one finishes, so the connection works. The clock runs on from the
	// stall mark and is not held again, though nothing else finishes.
	other := add("cccccccccccccccccccccccccccccccccccccccc", "stalledUP", 1)
	_, _ = m.SyncOnce(ctx)
	if d := w.download(t, other); d.State != "finished" {
		t.Fatalf("other one: %s", d.State)
	}
	for range 17 {
		w.clock = w.clock.Add(time.Hour)
		_, _ = m.SyncOnce(ctx)
	}
	if d := w.download(t, id); d.State != "stalled" {
		t.Fatalf("failed before its wait ran out: %s", d.State)
	}
	w.clock = w.clock.Add(2 * time.Hour)
	_, _ = m.SyncOnce(ctx)
	for _, x := range []int64{id, dead} {
		if d := w.download(t, x); d.State != "failed" || d.StateReason == nil || !strings.HasPrefix(*d.StateReason, StallPrefix) {
			t.Fatalf("download %d: %s %v, want given up for no progress", x, d.State, d.StateReason)
		}
	}
}

// A finish on one Downloader says nothing about another one's connection.
func TestLastFinishedIsPerDownloader(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	ctx := context.Background()
	at := w.clock.Add(-time.Hour)
	d := w.download(t, id)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		d.ID, d.ExternalID, d.ReleaseID, d.SlotIDs, d.State, d.FinishedAt = 0, "dddddddddddddddddddddddddddddddddddddddd", nil, []int64{}, "finished", &at
		_, err := database.Insert(tx, "downloads", &d, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := lastFinished(ctx, w.s.Read(), d.DownloaderID); !got.Equal(at) {
		t.Fatalf("own Downloader: got %v, want %v", got, at)
	}
	if got := lastFinished(ctx, w.s.Read(), d.DownloaderID+1); !got.IsZero() {
		t.Fatalf("another Downloader: got %v, want none", got)
	}
}
