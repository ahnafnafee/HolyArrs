package jobs

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A send must not wait behind the searches queued before it, including one
// queued by an earlier version (#2236).
func TestGrabRunsBeforeQueuedSearches(t *testing.T) {
	s := newStore(t, t.TempDir())
	defer s.Close()
	opts := fastOpts()
	opts.Workers = 1
	q := New(s, opts)
	ctx := context.Background()
	var mu sync.Mutex
	var ran []int64
	note := func(_ context.Context, r *Run) error {
		mu.Lock()
		defer mu.Unlock()
		ran = append(ran, r.Job.ID)
		return nil
	}
	q.Handle(KindSearchAlbum, note)
	q.Handle(KindGrab, note)
	var searches []int64
	for range 3 {
		id, _, err := q.Enqueue(ctx, KindSearchAlbum, nil, nil, "", me)
		if err != nil {
			t.Fatal(err)
		}
		searches = append(searches, id)
	}
	sub := &database.Subject{Type: "slot", ID: 1}
	old, _, err := q.Enqueue(ctx, KindGrab, sub, nil, "grab:1:1", me)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET priority = 'normal' WHERE id = ?", old)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fresh, _, err := q.Enqueue(ctx, KindGrab, sub, nil, "grab:1:2", me)
	if err != nil {
		t.Fatal(err)
	}
	if p := getJob(t, s, fresh).Priority; p != "now" {
		t.Fatalf("a new send has priority %q, want now", p)
	}
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	waitState(t, s, searches[2], "done")
	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 5 || ran[0] != old || ran[1] != fresh {
		t.Fatalf("ran %v, want the sends %d and %d first", ran, old, fresh)
	}
}
