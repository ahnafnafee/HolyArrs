package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// gatedFeed is a feed whose server drops every connection until up is set.
func gatedFeed(t *testing.T, up *atomic.Bool) string {
	t.Helper()
	feed := &liveFeed{}
	feed.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, "")))
	live, err := url.Parse(feed.url(t))
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Host, r.Out.URL.Scheme, r.Out.URL.Path = live.Host, live.Scheme, live.Path
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = c.Close()
			}
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/api"
}

// A missed nightly search runs as soon as the computer is on, before the VPN
// or Prowlarr is up. It asks again a minute later and picks the Release.
func TestSearch_SourceDownIsAskedAgain(t *testing.T) {
	var up atomic.Bool
	f := seed(t, gatedFeed(t, &up))
	ctx := context.Background()
	q := jobs.New(f.s, jobs.Options{Workers: 1, BaseBackoff: 5 * time.Millisecond, PollInterval: 5 * time.Millisecond})
	sr := &Searcher{Store: f.s, Queue: q}
	sr.Register(q)
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	id, _, err := q.Enqueue(ctx, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"bulk": true}, "search_slot:1", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	waitTry := func(try int) (j domain.Job) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if err := database.Get(ctx, f.s.Read(), "jobs", id, &j); err != nil {
				t.Fatal(err)
			}
			if j.Attempt >= try && j.State != "running" {
				return j
			}
		}
		t.Fatalf("no try %d: %+v", try, j)
		return j
	}
	// The first try asks the Source; the second finds it paused.
	for i, wait := range []time.Duration{time.Minute, 2 * time.Minute} {
		j := waitTry(i + 1)
		if left := time.Until(j.RunAfter); j.State != "queued" || left < wait-10*time.Second || left > wait+10*time.Second {
			t.Fatalf("try %d: job %s, next in %s, want %s", i+1, j.State, left, wait)
		}
		if st := slotState(t, f).State; st != mediafiles.SlotWanted {
			t.Fatalf("try %d left the Slot %s", i+1, st)
		}
		if i == 1 {
			up.Store(true)
			exec(t, f, `UPDATE sources SET paused_until = '2000-01-01T00:00:00Z'`)
		}
		exec(t, f, `UPDATE jobs SET run_after = '2000-01-01T00:00:00Z'`)
	}
	if j := waitTry(3); j.State != "done" || j.Result["chosen_release_id"] == nil {
		t.Fatalf("Source back: job %s %v %v", j.State, j.Result, j.Error)
	}
	var lines int
	if err := f.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = ?", EventSearchFailed).Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("%d History lines for one outage (%v)", lines, err)
	}
}

// Only a search on its own waits for a Source out of reach: a person's
// answer, a refused sign-in and the last try end as before.
func TestEndNoAnswer(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	sr := &Searcher{Store: f.s}
	for _, c := range []struct {
		name           string
		why            string
		try            int
		failed, person bool
		later, err     bool
	}{
		{"down", KindDown, 1, true, false, true, true},
		{"paused as down", KindDown, 2, false, false, true, true},
		{"last try, paused", KindDown, 5, false, false, false, false},
		{"last try, failed", KindDown, 5, true, false, false, true},
		{"a person's", KindDown, 1, true, true, false, true},
		{"refused sign-in", KindLoginRefused, 1, true, false, false, true},
		{"paused for too many asks", KindRateLimited, 1, false, false, false, false},
	} {
		r := &jobs.Run{Job: domain.Job{Attempt: c.try, MaxAttempts: 5}}
		err := sr.endNoAnswer(context.Background(), r, domain.System, 1, f.slotID, "no Source answered", nil, []skippedSource{{ID: 1, Name: "A", Why: c.why}}, c.failed, c.person)
		_, later := err.(interface{ RetryAt() time.Time })
		if later != c.later || (err != nil) != c.err {
			t.Errorf("%s: %v, again later %t", c.name, err, later)
		}
	}
}

// Season and album searches wait for the Source too, with every Slot back
// on the wanted list in the meantime.
func TestSearch_SeasonAndAlbumAreAskedAgain(t *testing.T) {
	var up atomic.Bool
	show := seedShow(t, gatedFeed(t, &up), nil)
	artist := seedArtist(t, gatedFeed(t, &up))
	for _, c := range []struct {
		name, kind  string
		f           fixture
		part, verID int64
	}{
		{"season", jobs.KindSearchSeason, show.fixture, show.parts[1], show.verID},
		{"album", jobs.KindSearchAlbum, artist.fixture, artist.albums[lta], artist.verID},
	} {
		ctx := context.Background()
		q := jobs.New(c.f.s, jobs.Options{Workers: 1, BaseBackoff: 5 * time.Millisecond, PollInterval: 5 * time.Millisecond})
		(&Searcher{Store: c.f.s, Queue: q}).Register(q)
		if err := q.Start(ctx); err != nil {
			t.Fatal(err)
		}
		id, _, err := q.Enqueue(ctx, c.kind, &domain.Subject{Type: "part", ID: c.part}, map[string]any{"version_id": c.verID, "bulk": true}, "", domain.System)
		if err != nil {
			t.Fatal(err)
		}
		var j domain.Job
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && (j.Attempt == 0 || j.State == "running"); time.Sleep(5 * time.Millisecond) {
			if err := database.Get(ctx, c.f.s.Read(), "jobs", id, &j); err != nil {
				t.Fatal(err)
			}
		}
		q.Stop()
		if left := time.Until(j.RunAfter); j.State != "queued" || left < 50*time.Second {
			t.Errorf("%s: job %s, next in %s", c.name, j.State, left)
		}
		var busy int
		if err := c.f.s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = 'searching'").Scan(&busy); err != nil || busy != 0 {
			t.Errorf("%s: %d Slots still searching (%v)", c.name, busy, err)
		}
	}
}
