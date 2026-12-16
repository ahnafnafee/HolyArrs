package shows

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A missed show refresh that runs before the network is up waits a minute
// for another try instead of ending with every show failed.
func TestScheduledShowRefreshWaitsForTheNetwork(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	src := &fakeShows{}
	q := jobs.New(s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond, BaseBackoff: 5 * time.Millisecond})
	svc := New(&library.Service{Store: s, Queue: q, Shows: metadata.ShowSources{"tmdb": src}, Now: func() time.Time { return now }})
	svc.Register(q)
	addShowFolder(t, s)
	src.set(labShow("tmdb", "1"), "tmdb:1")
	if _, _, err := svc.AddShow(ctx, "tmdb:1", ShowAddOptions{}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET refreshed_at = '2000-01-01T00:00:00Z'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	src.mu.Lock()
	src.err = metadata.ErrServiceUnavailable
	src.mu.Unlock()
	id, _, err := q.Enqueue(ctx, KindRefreshShows, nil, map[string]any{"scheduled": true}, "schedule:refresh_shows", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	var j domain.Job
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && (j.Attempt == 0 || j.State == "running"); time.Sleep(5 * time.Millisecond) {
		if err := database.Get(ctx, s.Read(), "jobs", id, &j); err != nil {
			t.Fatal(err)
		}
	}
	if left := time.Until(j.RunAfter); j.State != "queued" || left < 50*time.Second {
		t.Fatalf("job %s, next in %s, result %v", j.State, left, j.Result)
	}
}

// partShows is out of reach for some shows only, like one of two sources.
type partShows struct {
	*fakeShows
	down map[string]bool
}

func (p partShows) Show(ctx context.Context, id string) (metadata.Show, error) {
	if p.down[id] {
		return metadata.Show{}, metadata.ErrServiceUnavailable
	}
	return p.fakeShows.Show(ctx, id)
}

// Three shows whose source stays down come first in the list: the last try
// still goes on to the show that answers.
func TestScheduledShowRefreshLastTryPassesShowsThatAreDown(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	src := partShows{&fakeShows{}, map[string]bool{}}
	q := jobs.New(s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	svc := New(&library.Service{Store: s, Queue: q, Shows: metadata.ShowSources{"tmdb": src}, Now: func() time.Time { return now }})
	svc.Register(q)
	addShowFolder(t, s)
	for i, name := range []string{"Alpha", "Beta", "Gamma", "Omega"} {
		id := strconv.Itoa(i + 1)
		sh := labShow("tmdb", id)
		sh.Name, sh.IDs = name, map[string]string{"tmdb": id}
		src.set(sh, "tmdb:"+id)
		if _, _, err := svc.AddShow(ctx, "tmdb:"+id, ShowAddOptions{}, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"1", "2", "3"} {
		src.down[k], src.down["tmdb:"+k] = true, true
	}
	sqlDo := func(text string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(text); return err }); err != nil {
			t.Fatal(err)
		}
	}
	sqlDo("DELETE FROM jobs")
	sqlDo("UPDATE titles SET refreshed_at = '2000-01-01T00:00:00Z'")
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	id, _, err := q.Enqueue(ctx, KindRefreshShows, nil, map[string]any{"scheduled": true}, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	wait := func(try int) (j domain.Job) {
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && (j.Attempt < try || j.State == "running"); time.Sleep(5 * time.Millisecond) {
			if err := database.Get(ctx, s.Read(), "jobs", id, &j); err != nil {
				t.Fatal(err)
			}
		}
		return j
	}
	if j := wait(1); j.State != "queued" {
		t.Fatalf("first try: job %s %v", j.State, j.Result)
	}
	sqlDo("UPDATE jobs SET attempt = 4, run_after = '2000-01-01T00:00:00Z'")
	if j := wait(5); j.State != "done" || j.Result["refreshed"] != float64(1) {
		t.Fatalf("last try: job %s %v", j.State, j.Result)
	}
}
