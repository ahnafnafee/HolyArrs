package subtitles

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
)

// liveJobs queues real Jobs that no worker runs, so they stay live in the
// jobs table the cap and the pause read.
type liveJobs struct {
	t *testing.T
	q *jobs.Queue
}

func newLiveJobs(t *testing.T, f *fix) liveJobs {
	return liveJobs{t: t, q: jobs.New(f.st, jobs.Options{Workers: 1})}
}

func (l liveJobs) add(kind string, id int64, params map[string]any, key string) int64 {
	l.t.Helper()
	jid, created, err := l.q.Enqueue(context.Background(), kind, &domain.Subject{Type: "file", ID: id}, params, key, domain.System)
	if err != nil || !created {
		l.t.Fatalf("enqueue %s: %v %v", kind, created, err)
	}
	return jid
}

// makes queues n live makes a search asked for, and byHand more that a
// person picked, each for a File of its own.
func (l liveJobs) makes(n, byHand int) {
	for i := range n + byHand {
		req := MakeRequest{Want: Want{Language: "de"}, SiteID: 1, SiteKey: "k", ByHand: i >= n}
		id := int64(9000 + i)
		l.add(KindMake, id, makeParams(req), makeKey(id, req.Want))
	}
}

// A search queues no more than makeCap makes. One past the cap waits for a
// later search: no lower-ranked file is saved in its place, and the wish is
// tried again on the usual schedule.
func TestMakeCap_SearchWaitsPastTheCap(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	p := pluginStub()
	s, q := svc(t, f, &fakesite.Site{})
	withPluginSite(t, f, p, nil)
	wishAll(t, f, Want{Language: "fr"})
	live := newLiveJobs(t, f)
	live.makes(makeCap, 2)

	res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	if err != nil || len(res.Outcomes) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	o := res.Outcomes[0]
	if o.Result != "none_good_enough" || !strings.Contains(o.Reason, "3 subtitles are already being made") || o.Path != "" {
		t.Fatalf("outcome %+v", o)
	}
	if len(*q) != 0 {
		t.Fatalf("queued past the cap: %+v", *q)
	}
	if rows, _ := stopgapRows(ctx, f.st.Read(), f.movieFile); len(rows) != 0 {
		t.Fatalf("saved another file instead: %+v", rows)
	}
	var next string
	if err := f.st.Read().QueryRow("SELECT next_try_at FROM subtitles WHERE file_id = ? AND place = 'wish' AND language = 'fr'", f.movieFile).Scan(&next); err != nil || next == "" {
		t.Fatalf("next try %q %v", next, err)
	}

	// A make that is already live for this File and language is no new one:
	// asking again at the cap is no error, and queues nothing more.
	if err := s.QueueMake(ctx, 9000, MakeRequest{Want: Want{Language: "de"}, SiteID: 1, SiteKey: "k"}); err != nil || len(*q) != 0 {
		t.Fatalf("the live make itself: %v %+v", err, *q)
	}
	// Nor while it waits a minute under its second key: no second make.
	*q = nil
	waitReq := MakeRequest{Want: Want{Language: "fr"}, SiteID: 1, SiteKey: "audio-1"}
	live.add(KindMake, f.ep1File, makeParams(waitReq), makeKey(f.ep1File, waitReq.Want)+":wait")
	if err := s.QueueMake(ctx, f.ep1File, waitReq); err != nil || len(*q) != 0 {
		t.Fatalf("queued beside its waiting make: %v %+v", err, *q)
	}
	// A person's pick is never held back by the cap.
	*q = nil
	if err := s.QueueMake(ctx, f.movieFile, MakeRequest{Want: Want{Language: "fr"}, SiteID: 1, SiteKey: "audio-1", ByHand: true}); err != nil || len(*q) != 1 {
		t.Fatalf("by hand: %v %+v", err, *q)
	}
}

// Below the cap, and with the makes people picked not counted, a search
// queues its make as before.
func TestMakeCap_BelowTheCapQueues(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s, q := svc(t, f, &fakesite.Site{})
	withPluginSite(t, f, pluginStub(), nil)
	wishAll(t, f, Want{Language: "fr"})
	newLiveJobs(t, f).makes(makeCap-1, 5)
	res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	if err != nil || res.Outcomes[0].Result != "making" || len(*q) != 1 || (*q)[0].kind != KindMake {
		t.Fatalf("%+v %v %+v", res, err, *q)
	}
	if err := s.QueueMake(ctx, 1, MakeRequest{Want: Want{Language: "es"}}); err != nil {
		t.Fatalf("below the cap: %v", err)
	}
}

// While the scheduled search for missing subtitles runs, a make a search
// asked for waits, a minute at a time, without counting toward the day a
// make waits for its plugin. A person's pick goes ahead.
func TestMakePause_WaitsWhileTheScheduledSearchRuns(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	p := pluginStub()
	s, q := svc(t, f, &fakesite.Site{})
	withPluginSite(t, f, p, nil)
	wishAll(t, f, Want{Language: "fr"})
	if _, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System); err != nil || len(*q) != 1 {
		t.Fatalf("%v %+v", err, *q)
	}
	params := (*q)[0].params
	key := makeKey(f.movieFile, Want{Language: "fr"})
	run := func(params map[string]any) *jobs.Run {
		t.Helper()
		*q = nil
		r := &jobs.Run{Job: jobs.Job{Subject: &domain.Subject{Type: "file", ID: f.movieFile}, Params: params, DedupeKey: &key}}
		if err := s.handleMake(ctx, r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	live := newLiveJobs(t, f)

	// The scheduled Job itself is live.
	sweep := live.add(KindMissing, 0, nil, "schedule:"+KindMissing)
	r := run(params)
	if !strings.Contains(str(r.Result()["waiting"]), "scheduled subtitle search") || len(*q) != 1 || len(p.made) != 0 {
		t.Fatalf("not held: %+v %+v made %d", r.Result(), *q, len(p.made))
	}
	again := (*q)[0]
	if again.kind != KindMake || again.key != key+":wait" || again.at.Sub(now()) > makeRetryEvery || again.params["wait_since"] != nil {
		t.Fatalf("queued again %+v", again)
	}
	if err := live.q.Cancel(ctx, sweep); err != nil {
		t.Fatal(err)
	}

	// A File search the sweep queued is live; one queued another way is not
	// the sweep and holds nothing.
	other := live.add(KindSearch, 7001, nil, "other")
	if r := run(params); r.Result()["waiting"] != nil {
		t.Fatalf("held by a search the sweep did not queue: %+v", r.Result())
	}
	if err := live.q.Cancel(ctx, other); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.made = nil
	p.mu.Unlock()
	live.add(KindSearch, 7002, map[string]any{"sweep": true}, "sweep-search")
	if r := run(params); r.Result()["waiting"] == nil || len(p.made) != 0 {
		t.Fatalf("not held by the sweep's search: %+v", r.Result())
	}

	// A person's pick goes ahead while the sweep runs.
	hand := makeParams(MakeRequest{Want: Want{Language: "fr"}, SiteID: int64(params["site_id"].(float64)), SiteKey: "audio-1", SiteLanguage: "fr", ByHand: true})
	if r := run(hand); r.Result()["waiting"] != nil || r.Result()["path"] != movieFr || len(p.made) != 1 {
		t.Fatalf("by hand: %+v made %d", r.Result(), len(p.made))
	}
	if rows, _ := stopgapRows(ctx, f.st.Read(), f.movieFile); len(rows) != 1 || *rows[0].Made != sites.Transcribed {
		t.Fatalf("saved %+v", rows)
	}
}

// The sweep marks the File searches it queues, so the pause can see them.
func TestMakePause_SweepMarksItsSearches(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s, q := svc(t, f, fakesite.Lab())
	wishAll(t, f, Want{Language: "en"})
	if err := s.handleMissing(ctx, &jobs.Run{}); err != nil || len(*q) == 0 {
		t.Fatalf("%v %+v", err, *q)
	}
	for _, j := range *q {
		if j.kind != KindSearch || j.params["sweep"] != true {
			t.Fatalf("queued %+v", j)
		}
	}
	// The real queue keeps the mark where sweepRunning reads it.
	live := newLiveJobs(t, f)
	if on, err := s.sweepRunning(ctx); on || err != nil {
		t.Fatalf("running with nothing queued: %v", err)
	}
	live.add(KindSearch, f.movieFile, (*q)[0].params, "s")
	if on, err := s.sweepRunning(ctx); !on || err != nil {
		t.Fatalf("the sweep's search not seen: %v", err)
	}
}

func str(v any) string { s, _ := v.(string); return s }
