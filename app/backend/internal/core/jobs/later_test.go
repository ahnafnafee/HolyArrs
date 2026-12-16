package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestLaterWaits(t *testing.T) {
	cause := errors.New("down")
	for try, want := range map[int]time.Duration{0: 1, 1: 1, 2: 2, 3: 4, 4: 8, 9: 8} {
		err := (&Run{Job: Job{Attempt: try}}).Later(cause)
		left := time.Until(err.(*laterError).RetryAt())
		if !errors.Is(err, cause) || err.Error() != "down" || left > want*time.Minute || left < want*time.Minute-5*time.Second {
			t.Errorf("try %d waits %s, want %d min", try, left, want)
		}
	}
}

// A schedule waiting between tries starts at once when a person asks for it;
// another ask from HolyArrs itself leaves the wait alone.
func TestRunNowDoesNotWaitOutThePause(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	q := New(s, Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	ran := make(chan struct{}, 9)
	q.Handle("refresh_titles", func(_ context.Context, r *Run) error {
		ran <- struct{}{}
		return r.Later(errors.New("down"))
	})
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	ask := func(params map[string]any) (started bool) {
		_, _, err := q.Enqueue(ctx, "refresh_titles", nil, params, "schedule:refresh_titles", database.System)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-ran:
		case <-time.After(400 * time.Millisecond):
			return false
		}
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if js, _ := database.Select[Job](ctx, s.Read(), "jobs", "state = 'queued'"); len(js) == 1 {
				break
			}
		}
		return true
	}
	if !ask(map[string]any{"scheduled": true}) {
		t.Fatal("the first try did not run")
	}
	if ask(map[string]any{"scheduled": true}) {
		t.Fatal("a second scheduled ask cut the wait short")
	}
	if !ask(map[string]any{"scheduled": true, "by_hand": true}) {
		t.Fatal("Run now waited out the pause")
	}
}

// Scheduled work still waiting at a restart starts its tries over; other
// Jobs, and one a crash cut off, keep their count.
func TestStartGivesWaitingSchedulesTheirTriesBack(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	q := New(s, Options{Workers: 1})
	want := map[int64]int{}
	for _, c := range []struct {
		kind   string
		params map[string]any
		state  string
		want   int
	}{
		{"refresh_titles", map[string]any{"scheduled": true}, "queued", 0},
		{KindSearchSlot, nil, "queued", 0},
		{KindSearchSeason, map[string]any{"bulk": true}, "queued", 0},
		{KindSearchAlbum, map[string]any{"by_hand": true}, "queued", 4},
		{"refresh_title", nil, "queued", 4},
		{"refresh_titles", map[string]any{"scheduled": true}, "running", 4},
	} {
		id, _, err := q.EnqueueAt(ctx, c.kind, nil, c.params, "", database.System, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE jobs SET attempt = 4, state = ? WHERE id = ?", c.state, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		want[id] = c.want
	}
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	q.Stop()
	for id, n := range want {
		var j Job
		if err := database.Get(ctx, s.Read(), "jobs", id, &j); err != nil || j.Attempt != n {
			t.Errorf("job %v %s: attempt %d, want %d (%v)", j.Params, j.State, j.Attempt, n, err)
		}
		if waits := time.Until(j.RunAfter) > time.Minute; waits != (j.Params["scheduled"] == nil || n > 0) {
			t.Errorf("job %v: next try %s", j.Params, j.RunAfter)
		}
	}
}
