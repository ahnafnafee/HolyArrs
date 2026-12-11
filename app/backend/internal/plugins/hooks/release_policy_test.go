package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func policyReq() releasepolicy.Request {
	return releasepolicy.Request{
		Candidates: []releasepolicy.Candidate{{ID: 1, Name: "Example.2026.1080p.BluRay-GRP", Slots: []int{1}}, {ID: 2, Name: "Example.2026.1080p.BluRay-OTHER", Slots: []int{1}}},
		Slots:      []releasepolicy.Slot{{ID: 1, CurrentName: "Example.2026.1080p.BluRay-OLD"}},
	}
}

func evalWith(t *testing.T, req releasepolicy.Request, reply string) (releasepolicy.Answer, error) {
	t.Helper()
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	stub(t, b, "pre", ReleasePolicy, func(Job) Answer { return Answer{Data: json.RawMessage(reply)} })
	return EvaluateReleasePolicy(context.Background(), b, "pre", req)
}

func TestEvaluateReleasePolicyAnswers(t *testing.T) {
	ok := `{"candidates":[{"id":1,"prefer":true,"badge":"APPROVED"},{"id":2,"gate":"hold_auto","reason":"Waiting for review"}],"upgrades":[{"candidate":1,"slot":1,"reason":"Approved replacement"}]}`
	a, err := evalWith(t, policyReq(), ok)
	if err != nil || len(a.Candidates) != 2 || !a.Candidates[0].Prefer || a.Candidates[1].Gate != releasepolicy.GateHoldAuto || len(a.Upgrades) != 1 {
		t.Fatalf("got %+v, %v", a, err)
	}
	for name, reply := range map[string]string{
		"unknown candidate":      `{"candidates":[{"id":9}]}`,
		"duplicate advice":       `{"candidates":[{"id":1},{"id":1,"prefer":true}]}`,
		"unknown gate":           `{"candidates":[{"id":1,"gate":"grab"}]}`,
		"upgrade slot not sent":  `{"upgrades":[{"candidate":1,"slot":3}]}`,
		"upgrade candidate none": `{"upgrades":[{"candidate":7,"slot":1}]}`,
		"duplicate upgrade":      `{"upgrades":[{"candidate":1,"slot":1},{"candidate":1,"slot":1}]}`,
		"markup reason":          `{"candidates":[{"id":1,"reason":"<b>x</b>"}]}`,
		"control in badge":       `{"candidates":[{"id":1,"badge":"a\nb"}]}`,
		"long badge":             `{"candidates":[{"id":1,"badge":"` + strings.Repeat("x", 25) + `"}]}`,
		"long reason":            `{"candidates":[{"id":1,"reason":"` + strings.Repeat("x", 201) + `"}]}`,
		"unknown field":          `{"candidates":[{"id":1,"score":9}]}`,
		"trailing data":          `{} {}`,
		"not an object":          `"nope"`,
		"invalid utf-8":          "{\"candidates\":[{\"id\":1,\"reason\":\"\xff\"}]}",
		"oversized":              `{"candidates":[{"id":1,"reason":"x"}],"pad":"` + strings.Repeat("x", policyMaxReply) + `"}`,
	} {
		if a, err := evalWith(t, policyReq(), reply); err == nil || len(a.Candidates)+len(a.Upgrades) != 0 {
			t.Errorf("%s: got %+v, %v", name, a, err)
		}
	}
}

func TestEvaluateReleasePolicyRequestChecks(t *testing.T) {
	var calls atomic.Int32
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	stub(t, b, "pre", ReleasePolicy, func(Job) Answer { calls.Add(1); return Answer{Data: json.RawMessage(`{}`)} })
	mut := func(f func(*releasepolicy.Request)) releasepolicy.Request {
		r := policyReq()
		f(&r)
		return r
	}
	for name, r := range map[string]releasepolicy.Request{
		"id zero":        mut(func(r *releasepolicy.Request) { r.Candidates[0].ID = 0 }),
		"duplicate id":   mut(func(r *releasepolicy.Request) { r.Candidates[1].ID = 1 }),
		"empty name":     mut(func(r *releasepolicy.Request) { r.Candidates[0].Name = " " }),
		"non-utf8 name":  mut(func(r *releasepolicy.Request) { r.Candidates[0].Name = "a\xffb" }),
		"unknown slot":   mut(func(r *releasepolicy.Request) { r.Candidates[0].Slots = []int{4} }),
		"repeated slot":  mut(func(r *releasepolicy.Request) { r.Candidates[0].Slots = []int{1, 1} }),
		"duplicate slot": mut(func(r *releasepolicy.Request) { r.Slots = append(r.Slots, r.Slots[0]) }),
		"too many":       mut(func(r *releasepolicy.Request) { r.Candidates = make([]releasepolicy.Candidate, policyMaxCands+1) }),
		"huge name":      mut(func(r *releasepolicy.Request) { r.Candidates[0].Name = strings.Repeat("a", policyMaxName+1) }),
		"markup in slot": mut(func(r *releasepolicy.Request) { r.Slots[0].CurrentName = "<x>" }),
	} {
		if _, err := EvaluateReleasePolicy(context.Background(), b, "pre", r); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid requests reached the plugin %d times", calls.Load())
	}
	if a, err := EvaluateReleasePolicy(context.Background(), b, "pre", releasepolicy.Request{}); err != nil || len(a.Candidates) != 0 || calls.Load() != 0 {
		t.Fatalf("empty request: %+v %v %d calls", a, err, calls.Load())
	}
}

// A large lookup goes out in several jobs, each carrying only the slots its
// candidates name, and the answers are joined.
func TestEvaluateReleasePolicyChunks(t *testing.T) {
	req := releasepolicy.Request{}
	for i := 1; i <= 250; i++ {
		req.Candidates = append(req.Candidates, releasepolicy.Candidate{ID: i, Name: "R.S01E01-G", Slots: []int{i}})
		req.Slots = append(req.Slots, releasepolicy.Slot{ID: i})
	}
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	var jobs atomic.Int32
	stub(t, b, "pre", ReleasePolicy, func(j Job) Answer {
		jobs.Add(1)
		var in releasepolicy.Request
		_ = json.Unmarshal(j.Payload, &in)
		if len(in.Candidates) > policyChunk || len(in.Slots) != len(in.Candidates) || j.Op != "evaluate" {
			t.Errorf("job has %d candidates, %d slots, op %q", len(in.Candidates), len(in.Slots), j.Op)
		}
		var out releasepolicy.Answer
		for _, c := range in.Candidates {
			out.Candidates = append(out.Candidates, releasepolicy.Advice{ID: c.ID, Prefer: true})
		}
		raw, _ := json.Marshal(out)
		return Answer{Data: raw}
	})
	a, err := EvaluateReleasePolicy(context.Background(), b, "pre", req)
	if err != nil || len(a.Candidates) != 250 || jobs.Load() != 3 {
		t.Fatalf("%d advice, %d jobs, %v", len(a.Candidates), jobs.Load(), err)
	}
}

// One bad chunk discards the advice of the good ones.
func TestEvaluateReleasePolicyBadChunkDiscardsAll(t *testing.T) {
	req := releasepolicy.Request{}
	for i := 1; i <= 150; i++ {
		req.Candidates = append(req.Candidates, releasepolicy.Candidate{ID: i, Name: "R-G"})
	}
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	var n atomic.Int32
	stub(t, b, "pre", ReleasePolicy, func(Job) Answer {
		if n.Add(1) == 1 {
			return Answer{Data: json.RawMessage(`{"candidates":[{"id":1,"prefer":true}]}`)}
		}
		return Answer{Data: json.RawMessage(`{"candidates":[{"id":999}]}`)}
	})
	if a, err := EvaluateReleasePolicy(context.Background(), b, "pre", req); err == nil || len(a.Candidates) != 0 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestEvaluateReleasePolicyProviderFailures(t *testing.T) {
	// Not granted, or granted but never polling: no job, ErrNoProvider.
	for name, grants := range map[string][]string{"no grant": {"sources.releases"}, "no poll": {"sources.release-policy"}} {
		b := newTestBroker(map[string][]string{"pre": grants})
		if _, err := EvaluateReleasePolicy(context.Background(), b, "pre", policyReq()); !errors.Is(err, ErrNoProvider) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A plugin that reports an error.
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	stub(t, b, "pre", ReleasePolicy, func(Job) Answer { return Answer{Error: "review-policy down"} })
	if _, err := EvaluateReleasePolicy(context.Background(), b, "pre", policyReq()); err == nil || err.Error() != "review-policy down" {
		t.Errorf("plugin error: %v", err)
	}
}

func TestEvaluateReleasePolicyCanceledAndRevoked(t *testing.T) {
	grants := map[string][]string{"pre": {"sources.release-policy"}}
	b := newTestBroker(grants)
	got := make(chan struct{}, 1)
	// Takes the job and never answers.
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		b.mu.Lock()
		b.laneLocked("pre", ReleasePolicy).seen = b.now()
		b.mu.Unlock()
		if _, ok, _ := b.Next(ctx, "pre", ReleasePolicy, 5*time.Second); ok {
			got <- struct{}{}
		}
	}()
	time.Sleep(20 * time.Millisecond)

	cctx, ccancel := context.WithCancel(context.Background())
	res := make(chan error, 1)
	go func() { _, err := EvaluateReleasePolicy(cctx, b, "pre", policyReq()); res <- err }()
	<-got
	ccancel()
	if err := <-res; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}

	// Revoked: the token ends while the job waits.
	b2 := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	got2 := make(chan struct{}, 1)
	go func() {
		b2.mu.Lock()
		b2.laneLocked("pre", ReleasePolicy).seen = b2.now()
		b2.mu.Unlock()
		if _, ok, _ := b2.Next(ctx, "pre", ReleasePolicy, 5*time.Second); ok {
			got2 <- struct{}{}
		}
	}()
	time.Sleep(20 * time.Millisecond)
	go func() { _, err := EvaluateReleasePolicy(context.Background(), b2, "pre", policyReq()); res <- err }()
	<-got2
	b2.Drop("pre")
	if err := <-res; !errors.Is(err, ErrDropped) {
		t.Fatalf("revoked: %v", err)
	}
}

// Both methods of the route are for a plugin token that holds the scope.
func TestReleasePolicyRoutesAuthenticated(t *testing.T) {
	g := newRig(t, map[string][]string{"pre": {"sources.release-policy"}, "other": {"sources.releases"}})
	for _, m := range []string{"GET", "POST"} {
		for name, who := range map[string]*struct{ id string }{"scopeless plugin": {"other"}} {
			if w := g.do(plug(who.id), m, "/api/v1/plugin-hooks/release-policy", `{"job":"x"}`); w.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d", m, name, w.Code)
			}
		}
		for _, who := range []string{"owner"} {
			if w := g.do(owner, m, "/api/v1/plugin-hooks/release-policy", `{"job":"x"}`); w.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d", m, who, w.Code)
			}
		}
		if w := g.do(nil, m, "/api/v1/plugin-hooks/release-policy", `{"job":"x"}`); w.Code != http.StatusForbidden {
			t.Errorf("%s anonymous: %d", m, w.Code)
		}
	}
	// With the scope, an answer to no job is a plain 404 and not a 403.
	if w := g.do(plug("pre"), "POST", "/api/v1/plugin-hooks/release-policy", `{"job":"x"}`); w.Code != http.StatusNotFound {
		t.Errorf("granted POST: %d", w.Code)
	}
	if Scopes[ReleasePolicy] != "sources.release-policy" {
		t.Fatalf("scope %q", Scopes[ReleasePolicy])
	}
}

func TestEvaluateReleasePolicyRepeatedMembers(t *testing.T) {
	for name, reply := range map[string]string{
		"repeated id":           `{"candidates":[{"id":1,"id":2}]}`,
		"case variant":          `{"candidates":[{"id":1,"ID":2}]}`,
		"repeated list":         `{"candidates":[{"id":1}],"candidates":[{"id":2}]}`,
		"list case variant":     `{"candidates":[{"id":1}],"Candidates":[{"id":2}]}`,
		"repeated prefer":       `{"candidates":[{"id":1,"prefer":true,"prefer":false}]}`,
		"long s fold":           `{"upgrades":[{"candidate":1,"slot":1,"\u017flot":1}]}`,
		"kelvin fold":           `{"candidates":[{"id":1,"\u212aey":1}]}`,
		"repeated in upgrade":   `{"upgrades":[{"candidate":1,"slot":1,"slot":1}]}`,
		"repeated after nested": `{"candidates":[{"id":1}],"upgrades":[],"upgrades":[]}`,
	} {
		if a, err := evalWith(t, policyReq(), reply); err == nil || len(a.Candidates)+len(a.Upgrades) != 0 {
			t.Errorf("%s: %+v %v", name, a, err)
		}
	}
	if a, err := evalWith(t, policyReq(), `{"candidates":[{"id":1},{"id":2}]}`); err != nil || len(a.Candidates) != 2 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestEvaluateReleasePolicyActiveGuard(t *testing.T) {
	req := releasepolicy.Request{}
	for i := 1; i <= 150; i++ {
		req.Candidates = append(req.Candidates, releasepolicy.Candidate{ID: i, Name: "R-G"})
	}
	b := newTestBroker(map[string][]string{"pre": {"sources.release-policy"}})
	var jobs atomic.Int32
	stub(t, b, "pre", ReleasePolicy, func(Job) Answer { jobs.Add(1); return Answer{Data: json.RawMessage(`{}`)} })
	var asked int
	a, err := EvaluateReleasePolicyActive(context.Background(), b, "pre", req, func() bool { asked++; return asked == 1 })
	if !errors.Is(err, ErrPolicyInactive) || len(a.Candidates) != 0 || jobs.Load() != 1 {
		t.Fatalf("%+v %v after %d jobs", a, err, jobs.Load())
	}
	jobs.Store(0)
	if _, err := EvaluateReleasePolicyActive(context.Background(), b, "pre", req, func() bool { return false }); !errors.Is(err, ErrPolicyInactive) || jobs.Load() != 0 {
		t.Fatalf("%v after %d jobs", err, jobs.Load())
	}
}

// The release-policy POST takes exactly one complete, bounded envelope.
func TestReleasePolicyPostStrictEnvelope(t *testing.T) {
	good := `{"candidates":[{"id":1,"prefer":true}]}`
	for name, c := range map[string]struct {
		envelope func(job string) string
		code     int
		takes    bool
	}{
		"exact":             {func(j string) string { return `{"job":"` + j + `","data":` + good + `}` }, http.StatusNoContent, true},
		"trailing value":    {func(j string) string { return `{"job":"` + j + `","data":{}} {"job":"` + j + `"}` }, http.StatusBadRequest, false},
		"trailing garbage":  {func(j string) string { return `{"job":"` + j + `","data":{}}}` }, http.StatusBadRequest, false},
		"repeated job":      {func(j string) string { return `{"job":"x","job":"` + j + `","data":{}}` }, http.StatusBadRequest, false},
		"case variant data": {func(j string) string { return `{"job":"` + j + `","data":{},"Data":{}}` }, http.StatusBadRequest, false},
		"repeated in data":  {func(j string) string { return `{"job":"` + j + `","data":{"candidates":[{"id":1,"id":1}]}}` }, http.StatusBadRequest, false},
		"unknown member":    {func(j string) string { return `{"job":"` + j + `","data":{},"extra":1}` }, http.StatusBadRequest, false},
		"overflow": {func(j string) string {
			return `{"job":"` + j + `","data":{"pad":"` + strings.Repeat("x", policyEnvelopeMax) + `"}}`
		}, http.StatusRequestEntityTooLarge, false},
		"no job": {func(string) string { return `{"data":{}}` }, http.StatusBadRequest, false},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t, map[string][]string{"pre": {"sources.release-policy"}})
			b := g.h.Reg.Broker
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			// A provider must have polled once before the broker accepts a call.
			if _, _, err := b.Next(ctx, "pre", ReleasePolicy, 0); err != nil {
				t.Fatal(err)
			}
			res := make(chan error, 1)
			var got releasepolicy.Answer
			go func() {
				var err error
				got, err = EvaluateReleasePolicy(ctx, b, "pre", policyReq())
				res <- err
			}()
			var job Job
			r := httptest.NewRequestWithContext(webserver.ContextWith(ctx, *plug("pre")), "GET", "/api/v1/plugin-hooks/release-policy", nil)
			w := httptest.NewRecorder()
			g.mux.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("GET: %d %s", w.Code, w.Body)
			}
			if err := json.Unmarshal(w.Body.Bytes(), &job); err != nil || job.ID == "" || job.Op != "evaluate" {
				t.Fatalf("invalid job: %+v, %v", job, err)
			}
			if w := g.do(plug("pre"), "POST", "/api/v1/plugin-hooks/release-policy", c.envelope(job.ID)); w.Code != c.code {
				t.Fatalf("POST: %d %s", w.Code, w.Body)
			}
			if !c.takes {
				// The job is still waiting: a good answer now settles it.
				if w := g.do(plug("pre"), "POST", "/api/v1/plugin-hooks/release-policy", `{"job":"`+job.ID+`","data":`+good+`}`); w.Code != http.StatusNoContent {
					t.Fatalf("follow-up POST: %d %s", w.Code, w.Body)
				}
			}
			err := <-res
			if err != nil || len(got.Candidates) != 1 || !got.Candidates[0].Prefer {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
