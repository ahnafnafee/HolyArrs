package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A search limit counts the calls made before a restart, or before the Source
// was changed: the site counts them too.
func TestSearchLimitHoldsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	var asked atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(tvRSS()))
	})
	f := seed(t, srv.URL+"/api")
	exec(t, f, `UPDATE sources SET limits = ? WHERE id = ?`, `{"searches_per_window":5,"window_seconds":86400}`, f.srcID)
	search := func(s *Searcher) error {
		var src domain.Source
		if err := database.Get(ctx, f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		cl, err := s.client(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		_, err = cl.get(ctx, "search", map[string][]string{"t": {"search"}})
		return err
	}
	for range 3 {
		if err := search(&Searcher{Store: f.s}); err != nil { // each one is a fresh start
			t.Fatal(err)
		}
	}
	s := &Searcher{Store: f.s}
	for range 2 {
		if err := search(s); err != nil {
			t.Fatal(err)
		}
	}
	var se *Error
	if err := search(&Searcher{Store: f.s}); !errors.As(err, &se) || se.Kind != KindRateLimited {
		t.Fatalf("after a restart at the limit: %v", err)
	}
	if se.RetryAfter < 23*time.Hour || se.RetryAfter > 24*time.Hour {
		t.Fatalf("waits %v, want until the first call leaves the day", se.RetryAfter)
	}
	// Changing the Source makes a new client; its used calls stay used.
	exec(t, f, `UPDATE sources SET limits = ? WHERE id = ?`, `{"searches_per_window":6,"window_seconds":86400}`, f.srcID)
	if err := search(s); err != nil {
		t.Fatalf("one more after raising the limit: %v", err)
	}
	if err := search(s); !errors.As(err, &se) {
		t.Fatalf("past the raised limit: %v", err)
	}
	if n := asked.Load(); n != 6 {
		t.Fatalf("the site was asked %d times, want 6", n)
	}
	// Another address has nothing used up.
	other := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tvRSS())) })
	exec(t, f, `UPDATE sources SET url = ? WHERE id = ?`, other.URL+"/api", f.srcID)
	if err := search(s); err != nil {
		t.Fatalf("at another address: %v", err)
	}
	exec(t, f, `UPDATE sources SET url = ? WHERE id = ?`, srv.URL+"/api", f.srcID)
	// So has another key: it is another account.
	old := New(Config{URL: srv.URL + "/api", APIKey: "one", PerWindow: 6, Window: 24 * time.Hour})
	old.hits = []time.Time{time.Now()}
	if n := len(s.newClient(f.srcID, Config{URL: srv.URL + "/api", APIKey: "two", PerWindow: 6, Window: 24 * time.Hour}, old).hits); n != 0 {
		t.Fatalf("with another key %d calls are used up", n)
	}
	// Calls older than the window no longer count, nor do another Source's.
	exec(t, f, `UPDATE source_calls SET at = ?`, database.FormatTime(time.Now().Add(-25*time.Hour)))
	if err := search(&Searcher{Store: f.s}); err != nil {
		t.Fatalf("a day later: %v", err)
	}
}

// With no limit nothing is read back, and more recorded calls than the limit
// still wait only for the newest ones to leave the window.
func TestSearchLimitReadBack(t *testing.T) {
	f := seed(t, "http://site.example/api")
	now := time.Now().UTC()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		for i := range 10 {
			i := i - 1 // the first one is from a clock that ran ahead
			if _, err := tx.Exec("INSERT INTO source_calls(source_id, at, op, ok, ms) VALUES (?, ?, 'search', 1, 5)",
				f.srcID, database.FormatTime(now.Add(-time.Duration(i)*time.Minute))); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		limit int
		want  int
	}{{0, 0}, {3, 3}, {100, 9}} {
		got := pastCalls(f.s, f.srcID, c.limit, time.Hour, now)
		if len(got) != c.want {
			t.Fatalf("limit %d: %d calls, want %d", c.limit, len(got), c.want)
		}
		for i := 1; i < len(got); i++ {
			if got[i].Before(got[i-1]) {
				t.Fatalf("limit %d: not oldest first: %v", c.limit, got)
			}
		}
	}
}

// A feed check that finds nothing new is stored when a daily limit needs it
// after a restart, and stays off the disk otherwise.
func TestQuietFeedCheckCountsForADailyLimit(t *testing.T) {
	for limits, want := range map[string]int{
		`{}`: 0,
		`{"searches_per_window":5,"window_seconds":3600}`:  0,
		`{"searches_per_window":5,"window_seconds":86400}`: 1,
	} {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(feedOf(""))) })
		f := seed(t, srv.URL+"/api")
		feedOn(t, f)
		exec(t, f, `UPDATE sources SET limits = ? WHERE id = ?`, limits, f.srcID)
		s := &Searcher{Store: f.s}
		if needed, _, err := s.ProbeFeed(context.Background(), time.Now()); needed || err != nil {
			t.Fatalf("%s: needed %v, %v", limits, needed, err)
		}
		if n := len(pastCalls(f.s, f.srcID, 100, 24*time.Hour, time.Now())); n != want {
			t.Errorf("%s: %d stored calls, want %d", limits, n, want)
		}
	}
}
