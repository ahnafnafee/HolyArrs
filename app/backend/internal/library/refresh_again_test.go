package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestAgainIfDown(t *testing.T) {
	down := fmt.Errorf("refresh: %w", metadata.ErrServiceUnavailable)
	sched := map[string]any{"scheduled": true}
	for _, c := range []struct {
		name               string
		params             map[string]any
		err                error
		try                int
		tried, all, failed int
		stop               bool
	}{
		{"first of many", sched, down, 1, 1, 500, 1, false},
		{"three in a row from the start", sched, down, 1, 3, 500, 3, true},
		{"timing out", sched, metadata.ErrServiceSlow, 1, 3, 500, 3, true},
		{"the last try goes through them all", sched, down, 5, 3, 500, 3, false},
		{"the last try, all failed", sched, down, 5, 500, 500, 500, true},
		{"the only one", sched, down, 1, 1, 1, 1, true},
		{"music", sched, metadata.ErrMusicUnavailable, 1, 2, 2, 2, true},
		{"another source answered", sched, down, 1, 4, 500, 3, false},
		{"another failure", sched, errors.New("the Title has no metadata id"), 1, 3, 3, 3, false},
		{"by hand", map[string]any{"scheduled": true, "by_hand": true}, down, 1, 3, 3, 3, false},
	} {
		r := &jobs.Run{Job: domain.Job{Params: c.params, Attempt: c.try, MaxAttempts: 5}}
		if stop, err := AgainIfDown(r, c.err, c.tried, c.all, c.failed); stop != c.stop || !errors.Is(err, c.err) {
			t.Errorf("%s: stop %t, %v", c.name, stop, err)
		}
	}
}

// offlineMovies answers no lookup until up is set.
type offlineMovies struct {
	countingMovies
	up atomic.Bool
}

func (p *offlineMovies) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if !p.up.Load() {
		p.calls.Add(1)
		return metadata.Movie{}, metadata.ErrServiceUnavailable
	}
	return p.movies.Movie(ctx, id)
}

// A missed refresh that runs before the network is up waits a minute and
// refreshes every movie once the server answers.
func TestScheduledMovieRefreshRunsAgainOnceTheNetworkIsUp(t *testing.T) {
	s := open(t)
	p := &offlineMovies{countingMovies: countingMovies{movies: addRefreshMovies(t, s, 5)}}
	q := jobs.New(s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	svc := &Service{Store: s, Queue: q, Metadata: p, Now: func() time.Time { return now }}
	svc.Register(q)
	ctx := context.Background()
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	id, _, err := q.Enqueue(ctx, KindRefreshTitles, nil, map[string]any{"scheduled": true}, "schedule:"+KindRefreshTitles, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var j domain.Job
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && (j.Attempt == 0 || j.State != "queued"); time.Sleep(5 * time.Millisecond) {
		if err := database.Get(ctx, s.Read(), "jobs", id, &j); err != nil {
			t.Fatal(err)
		}
	}
	if left := time.Until(j.RunAfter); j.State != "queued" || left < 50*time.Second || p.calls.Load() != 3 {
		t.Fatalf("network down: job %s, next in %s, %d lookups", j.State, left, p.calls.Load())
	}
	p.up.Store(true)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET run_after = '2000-01-01T00:00:00Z'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if j := waitRefreshJob(t, s, id); j.State != "done" || j.Result["refreshed"] != float64(5) {
		t.Fatalf("network up: job %s %v", j.State, j.Result)
	}
}

// Artists wait for the music server the same way.
func TestScheduledArtistRefreshRunsAgainOnceTheNetworkIsUp(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	if _, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM jobs; UPDATE titles SET refreshed_at = '2000-01-01T00:00:00Z'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	setErr := func(err error) { fm.mu.Lock(); fm.err = err; fm.mu.Unlock() }
	setErr(metadata.ErrMusicUnavailable)
	q := jobs.New(s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	svc.Queue = q
	svc.Register(q)
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	id, _, err := q.Enqueue(ctx, KindRefreshArtists, nil, map[string]any{"scheduled": true}, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var j domain.Job
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && (j.Attempt == 0 || j.State == "running"); time.Sleep(5 * time.Millisecond) {
		if err := database.Get(ctx, s.Read(), "jobs", id, &j); err != nil {
			t.Fatal(err)
		}
	}
	if left := time.Until(j.RunAfter); j.State != "queued" || left < 50*time.Second {
		t.Fatalf("server down: job %s, next in %s, %v", j.State, left, j.Result)
	}
	setErr(nil)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET run_after = '2000-01-01T00:00:00Z'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if j := waitRefreshJob(t, s, id); j.State != "done" || j.Result["refreshed"] != float64(1) {
		t.Fatalf("server up: job %s %v", j.State, j.Result)
	}
}
