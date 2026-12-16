package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Tests run as if HolyArrs had been up a long time; the grace test sets its own start.
func init() { startedAt = time.Time{} }

// capsServer answers caps while up is true, and fails otherwise.
func capsServer(t *testing.T, up *atomic.Bool, calls *atomic.Int32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !up.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`<caps><searching><search available="yes"/></searching></caps>`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A Source not used for the feed, paused because it failed while its
// network was still starting, is tried again once its wait is
// over and goes back to working on its own.
func TestFeedCheck_RetriesRestingSearchOnlySource(t *testing.T) {
	var up atomic.Bool
	var calls atomic.Int32
	up.Store(true)
	f := seed(t, capsServer(t, &up, &calls))
	exec(t, f, `UPDATE sources SET state = 'paused', pause_reason = 'down', paused_until = ?, extra = json_set(extra, '$.failures', '1')`,
		database.FormatTime(time.Now().Add(-time.Minute)))

	needed, _, err := (&Searcher{Store: f.s}).ProbeFeed(context.Background(), time.Now())
	if err != nil || !needed {
		t.Fatalf("probe: needed %v, error %v", needed, err)
	}
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)

	var src domain.Source
	if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
		t.Fatal(err)
	}
	if src.State != "enabled" || src.Extra["failures"] != "" {
		t.Fatalf("Source still resting: state %q extra %v", src.State, src.Extra)
	}
	if h := HealthOf(src); h.State != StateWorking {
		t.Fatalf("health %+v", h)
	}
}

// One still down stays paused with a longer wait, and one still waiting
// is not called at all.
func TestFeedCheck_RestingSourceStillDown(t *testing.T) {
	var up atomic.Bool
	var calls atomic.Int32
	f := seed(t, capsServer(t, &up, &calls))
	exec(t, f, `UPDATE sources SET state = 'paused', pause_reason = 'down', paused_until = ?, extra = json_set(extra, '$.failures', '1')`,
		database.FormatTime(time.Now().Add(-time.Minute)))
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)

	var src domain.Source
	if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
		t.Fatal(err)
	}
	if src.State != "paused" || src.PausedUntil == nil || !src.PausedUntil.After(time.Now()) || src.Extra["failures"] != "2" {
		t.Fatalf("still-down Source: state %q until %v extra %v", src.State, src.PausedUntil, src.Extra)
	}

	n := calls.Load()
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)
	if calls.Load() != n {
		t.Fatalf("a Source still waiting was called")
	}
}

// An enabled Source whose test failed while the network was still starting
// shows red until a call works. The feed check calls it again by itself,
// whether or not the Source is read for the feed.
func TestFeedCheck_ClearsFailedTestOnItsOwn(t *testing.T) {
	for _, feed := range []bool{false, true} {
		var up atomic.Bool
		var calls atomic.Int32
		up.Store(true)
		f := seed(t, capsServer(t, &up, &calls))
		exec(t, f, `UPDATE sources SET extra = json_set(extra, '$.test_failed', 'down', '$.cause', 'timeout')`)
		if !feed {
			exec(t, f, `UPDATE sources SET use_for = json_set(use_for, '$.feed', json('false'))`)
		}
		needed, _, err := (&Searcher{Store: f.s}).ProbeFeed(context.Background(), time.Now())
		if err != nil || !needed {
			t.Fatalf("feed %v: probe needed %v, error %v", feed, needed, err)
		}
		runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)

		var src domain.Source
		if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		if src.Extra["test_failed"] != "" {
			t.Fatalf("feed %v: failed test still shown: %v", feed, src.Extra)
		}
		if h := HealthOf(src); h.State != StateWorking {
			t.Fatalf("feed %v: health %+v", feed, h)
		}
	}
}

// Failures soon after start (a VPN still coming up) keep the shortest wait,
// however many there were; later ones climb the back-off as before.
func TestPause_StartupGraceKeepsShortWait(t *testing.T) {
	keep := startedAt
	t.Cleanup(func() { startedAt = keep })
	for _, c := range []struct {
		name    string
		started time.Duration
		most    time.Duration
		least   time.Duration
	}{
		{"just started", 0, 2 * time.Minute, 0},
		{"running an hour", time.Hour, 0, 30 * time.Minute},
	} {
		startedAt = time.Now().Add(-c.started)
		var up atomic.Bool
		var calls atomic.Int32
		f := seed(t, capsServer(t, &up, &calls))
		exec(t, f, `UPDATE sources SET extra = json_set(extra, '$.failures', '5')`)
		var src domain.Source
		if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		(&Searcher{Store: f.s}).pause(context.Background(), src, errors.New("dial tcp: connection refused"))
		if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		if src.PausedUntil == nil {
			t.Fatalf("%s: not paused", c.name)
		}
		wait := time.Until(*src.PausedUntil)
		if c.most > 0 && wait > c.most || wait < c.least {
			t.Fatalf("%s: wait %v", c.name, wait)
		}
		if c.started == 0 && src.Extra["failures"] != "1" {
			t.Fatalf("%s: failures counted up during the grace: %q", c.name, src.Extra["failures"])
		}
	}
}

// A Source that answers again tells open pages, so the red dot goes at once.
func TestRecovered_PublishesSource(t *testing.T) {
	var up atomic.Bool
	var calls atomic.Int32
	f := seed(t, capsServer(t, &up, &calls))
	exec(t, f, `UPDATE sources SET state = 'paused', pause_reason = 'down', extra = json_set(extra, '$.failures', '1')`)
	p := &pubs{}
	var src domain.Source
	if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
		t.Fatal(err)
	}
	(&Searcher{Store: f.s, Live: p}).recovered(context.Background(), src)
	if !slices.Contains(p.topics, "source") {
		t.Fatalf("topics %v", p.topics)
	}
}

func TestSourceManualRecovery(t *testing.T) {
	var up atomic.Bool
	var calls atomic.Int32
	f := seed(t, capsServer(t, &up, &calls))
	recovered := 0
	s := &Searcher{Store: f.s, OnRecovered: func(context.Context) { recovered++ }}
	h := &Handlers{Store: f.s, Search: func() *Searcher { return s }}
	run := func(try bool) {
		t.Helper()
		var src domain.Source
		if err := database.Get(t.Context(), f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.runTest(w, httptest.NewRequest("POST", "/", nil), src, try)
		if w.Code != http.StatusOK {
			t.Fatal(w.Body.String())
		}
	}
	for i, try := range []bool{false, true} {
		up.Store(false)
		run(try)
		if recovered != i {
			t.Fatal("failed test reported recovery")
		}
		up.Store(true)
		run(try)
		run(false)
		if recovered != i+1 {
			t.Fatalf("try=%v: %d recovery notifications, want %d", try, recovered, i+1)
		}
	}
}
