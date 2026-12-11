package sources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	policyHeldName   = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-OXBOW"
	policyNormalName = "Copper.Valley.S01E01.720p.WEB-DL.H.264-QUILL"
)

// policyServer answers every show search with the named releases.
func policyServer(t *testing.T, names ...string) string {
	t.Helper()
	var items strings.Builder
	for _, n := range names {
		fmt.Fprintf(&items, `<item><title>%s</title><pubDate>%s</pubDate><enclosure url="http://src/%s.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="seeders" value="50"/></item>`,
			n, time.Now().UTC().Format(time.RFC1123Z), n, int64(1200)<<20)
	}
	body := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>` + items.String() + `</channel></rss>`
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		_, _ = w.Write([]byte(body))
	})
	return srv.URL + "/api"
}

// policyBy answers hold_auto for the named releases and nothing for others.
type policyBy struct {
	mu    sync.Mutex
	hold  map[string]bool
	calls int
}

func (p *policyBy) ask(_ context.Context, _ string, req releasepolicy.Request, _ func() bool) (releasepolicy.Answer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	var ans releasepolicy.Answer
	for _, c := range req.Candidates {
		if p.hold[c.Name] {
			ans.Candidates = append(ans.Candidates, releasepolicy.Advice{ID: c.ID, Gate: releasepolicy.GateHoldAuto, Reason: "waiting for a verified copy"})
		}
	}
	return ans, nil
}

func selectPolicy(t *testing.T, f showFix, provider string) {
	t.Helper()
	exec(t, f.fixture, `UPDATE pick_rules SET body = json_set(body, '$.release_policy', ?)`, provider)
}

func policySlotRow(t *testing.T, f showFix) (held *int64, next *string, owners string) {
	t.Helper()
	id := f.slots["S01E01"]
	if err := f.s.Read().QueryRow(`SELECT held_release_id, next_try_at FROM slots WHERE id = ?`, id).Scan(&held, &next); err != nil {
		t.Fatal(err)
	}
	if held != nil {
		_ = f.s.Read().QueryRow(`SELECT COALESCE(json_extract(verdict, '$.policy_holds'), '') FROM releases WHERE id = ?`, *held).Scan(&owners)
	}
	return held, next, owners
}

// The unheld release takes the Slot; the policy-held one is passed over, not grabbed.
func TestReleasePolicy_NormalWinnerBeforeHeld(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName, policyNormalName), nil)
	selectPolicy(t, f, "review-policy")
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	var grabbed []int64
	sr := &Searcher{Store: f.s, ReleasePolicy: pol.ask, OnChosen: func(_ context.Context, _, rel int64) { grabbed = append(grabbed, rel) }}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if st := f.state(t, "S01E01"); st != mediafiles.SlotChosen {
		t.Fatalf("slot %s, want chosen", st)
	}
	if len(grabbed) != 1 || grabbed[0] != relByName(t, f.fixture, policyNormalName).ID {
		t.Fatalf("grabbed %v, want only the unheld release", grabbed)
	}
	if rs := relByName(t, f.fixture, policyHeldName).State; rs == "chosen" || rs == "held" {
		t.Fatalf("policy-held release is %s, want passed over", rs)
	}
}

// A policy-held release alone waits with no end, names its provider, and keeps that through a feed rejudge.
func TestReleasePolicy_IndefiniteHoldOwnerSurvivesRejudge(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	selectPolicy(t, f, "review-policy")
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	grabs := 0
	sr := &Searcher{Store: f.s, ReleasePolicy: pol.ask, OnChosen: func(context.Context, int64, int64) { grabs++ }}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	held, next, owners := policySlotRow(t, f)
	if f.state(t, "S01E01") != mediafiles.SlotHeld || held == nil || next != nil || !strings.Contains(owners, `"review-policy"`) {
		t.Fatalf("held=%v next=%v owners=%q, want an indefinite hold owned by review-policy", held, next, owners)
	}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	held, next, owners = policySlotRow(t, f)
	if f.state(t, "S01E01") != mediafiles.SlotHeld || next != nil || !strings.Contains(owners, `"review-policy"`) || grabs != 0 {
		t.Fatalf("after feed and grab: held=%v next=%v owners=%q grabs=%d", held, next, owners, grabs)
	}
}

// An older timed wait that comes due while the policy now holds the release does not grab it.
func TestReleasePolicy_DueTimedHoldBecomesPolicyHold(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	waitMinutes(t, f.fixture, 60)
	grabs := 0
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { grabs++ }}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if _, next, _ := policySlotRow(t, f); f.state(t, "S01E01") != mediafiles.SlotHeld || next == nil {
		t.Fatalf("want a timed hold first")
	}
	selectPolicy(t, f, "review-policy")
	sr.ReleasePolicy = pol.ask
	waitOver(t, f.fixture)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	_, next, owners := policySlotRow(t, f)
	if f.state(t, "S01E01") != mediafiles.SlotHeld || next != nil || !strings.Contains(owners, `"review-policy"`) || grabs != 0 {
		t.Fatalf("state %s next=%v owners=%q grabs=%d, want a policy hold and no grab", f.state(t, "S01E01"), next, owners, grabs)
	}
}

// A provider removed while its answer was in flight has no effect: no advice from it is used, the stock picker runs.
func TestReleasePolicy_ProviderGoneDuringAskIsStock(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	selectPolicy(t, f, "review-policy")
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	live := true
	sr := &Searcher{Store: f.s, ReleasePolicy: func(ctx context.Context, p string, r releasepolicy.Request, act func() bool) (releasepolicy.Answer, error) {
		a, err := pol.ask(ctx, p, r, act)
		live = false
		return a, err
	}, ReleasePolicyLive: func(string) bool { return live }}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if held, _, _ := policySlotRow(t, f); f.state(t, "S01E01") != mediafiles.SlotChosen || held != nil {
		t.Fatalf("slot %s, want chosen by the stock picker", f.state(t, "S01E01"))
	}
}

// A profile replaced while the answer was in flight: none of the old provider's advice is used.
func TestReleasePolicy_ProfileReplacedDuringAskIsStock(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	selectPolicy(t, f, "review-policy")
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	sr := &Searcher{Store: f.s, ReleasePolicy: func(ctx context.Context, p string, r releasepolicy.Request, act func() bool) (releasepolicy.Answer, error) {
		a, err := pol.ask(ctx, p, r, act)
		selectPolicy(t, f, "other")
		return a, err
	}}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if held, _, _ := policySlotRow(t, f); f.state(t, "S01E01") != mediafiles.SlotChosen || held != nil {
		t.Fatalf("slot %s, want chosen by the stock picker", f.state(t, "S01E01"))
	}
}

// A profile replaced between the answer and the settling write leaves the pick unsettled.
func TestReleasePolicy_ProfileReplacedBeforeSettleWriteDoesNotSettle(t *testing.T) {
	f := seedShow(t, policyServer(t, policyNormalName), nil)
	selectPolicy(t, f, "review-policy")
	preferAll := func(_ context.Context, _ string, r releasepolicy.Request, _ func() bool) (releasepolicy.Answer, error) {
		var a releasepolicy.Answer
		for _, c := range r.Candidates {
			a.Candidates = append(a.Candidates, releasepolicy.Advice{ID: c.ID, Prefer: true})
		}
		return a, nil
	}
	grabs := 0
	sr := &Searcher{Store: f.s, ReleasePolicy: preferAll, OnChosen: func(context.Context, int64, int64) { grabs++ }}
	beforeSettle = func(int64) { selectPolicy(t, f, "other") }
	defer func() { beforeSettle = nil }()
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	if f.state(t, "S01E01") == mediafiles.SlotChosen || grabs != 0 {
		t.Fatalf("slot %s, grabs %d: a pick shaped by a replaced provider settled", f.state(t, "S01E01"), grabs)
	}
}

// Without a provider the stock path runs and nothing is asked.
func TestReleasePolicy_NoProviderIsStock(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	sr := &Searcher{Store: f.s, ReleasePolicy: pol.ask}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if st := f.state(t, "S01E01"); st != mediafiles.SlotChosen || pol.calls != 0 {
		t.Fatalf("slot %s, calls %d, want chosen with no policy call", st, pol.calls)
	}
}

// A held candidate no Downloader can take reserves nothing: the Slot is not held for it.
func TestReleasePolicy_UngrabbableHeldCandidateReservesNothing(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	selectPolicy(t, f, "review-policy")
	pol := &policyBy{hold: map[string]bool{policyHeldName: true}}
	sr := &Searcher{Store: f.s, ReleasePolicy: pol.ask, HasDownloader: func(context.Context, string) bool { return false }}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	if held, _, _ := policySlotRow(t, f); held != nil || f.state(t, "S01E01") == mediafiles.SlotHeld {
		t.Fatalf("slot %s held on %v, want no hold without a Downloader", f.state(t, "S01E01"), held)
	}
}

// A due timed hold the policy now rejects frees its Slot and, until forced, a pick by hand of it is refused for that Slot.
func TestReleasePolicy_DueHoldRejectedNeedsForce(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName), nil)
	waitMinutes(t, f.fixture, 60)
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
	selectPolicy(t, f, "review-policy")
	sr.ReleasePolicy = func(_ context.Context, _ string, r releasepolicy.Request, _ func() bool) (releasepolicy.Answer, error) {
		return releasepolicy.Answer{Candidates: []releasepolicy.Advice{{ID: r.Candidates[0].ID, Gate: releasepolicy.GateReject, Reason: "blocked by policy"}}}, nil
	}
	waitOver(t, f.fixture)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	if st := f.state(t, "S01E01"); st != mediafiles.SlotWanted {
		t.Fatalf("slot %s, want looking again", st)
	}
	rel := relByName(t, f.fixture, policyHeldName)
	_, err := sr.Choose(context.Background(), rel.ID, f.slots["S01E01"], false, domain.System)
	var nf *NeedsForceError
	if !errors.As(err, &nf) || !strings.Contains(strings.Join(nf.Reasons, ";"), "blocked by policy") {
		t.Fatalf("Choose without force: %v, want a force request naming the refusal", err)
	}
}

// The old provider rejects the stock winner A and says nothing of B; B depends on the same batch, so it does not settle once the provider is replaced.
func TestReleasePolicy_SilentRivalOfRejectedWinnerIsGuarded(t *testing.T) {
	f := seedShow(t, policyServer(t, policyHeldName, policyNormalName), nil)
	selectPolicy(t, f, "review-policy")
	rejectA := func(_ context.Context, _ string, r releasepolicy.Request, _ func() bool) (releasepolicy.Answer, error) {
		var a releasepolicy.Answer
		for _, c := range r.Candidates {
			if c.Name == policyHeldName {
				a.Candidates = append(a.Candidates, releasepolicy.Advice{ID: c.ID, Gate: releasepolicy.GateReject, Reason: "blocked by policy"})
			}
		}
		return a, nil
	}
	grabs := 0
	sr := &Searcher{Store: f.s, ReleasePolicy: rejectA, OnChosen: func(context.Context, int64, int64) { grabs++ }}
	beforeSettle = func(int64) { selectPolicy(t, f, "other") }
	defer func() { beforeSettle = nil }()
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	if f.state(t, "S01E01") == mediafiles.SlotChosen || grabs != 0 {
		t.Fatalf("slot %s, grabs %d: the unadvised rival settled on a replaced provider's batch", f.state(t, "S01E01"), grabs)
	}
}

// A hold that became indefinite between the answer and the delayed due write is left alone, whether the answer holds or says nothing.
func TestReleasePolicy_DueWriteRechecksTimerAndRelease(t *testing.T) {
	for _, c := range []struct {
		name string
		gate string
	}{{"hold", releasepolicy.GateHoldAuto}, {"silent", ""}} {
		t.Run(c.name, func(t *testing.T) {
			f := seedShow(t, policyServer(t, policyHeldName), nil)
			waitMinutes(t, f.fixture, 60)
			grabs := 0
			sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { grabs++ }}
			runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, nil)
			selectPolicy(t, f, "review-policy")
			sr.ReleasePolicy = func(_ context.Context, _ string, r releasepolicy.Request, _ func() bool) (releasepolicy.Answer, error) {
				exec(t, f.fixture, `UPDATE slots SET next_try_at = NULL`) // another hold took the Slot while we asked
				var a releasepolicy.Answer
				if c.gate != "" {
					a.Candidates = append(a.Candidates, releasepolicy.Advice{ID: r.Candidates[0].ID, Gate: c.gate})
				}
				return a, nil
			}
			waitOver(t, f.fixture)
			runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
			held, next, owners := policySlotRow(t, f)
			if f.state(t, "S01E01") != mediafiles.SlotHeld || held == nil || next != nil || owners != "" || grabs != 0 {
				t.Fatalf("state %s held=%v next=%v owners=%q grabs=%d, want the other hold untouched and no grab", f.state(t, "S01E01"), held, next, owners, grabs)
			}
		})
	}
}
