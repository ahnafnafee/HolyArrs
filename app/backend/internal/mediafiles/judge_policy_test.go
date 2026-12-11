package mediafiles

import (
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func policyJudge(name string, rules PickRulesBody, mod func(*ReleaseFacts, *SlotSet), cur *Current) (ReleaseFacts, Verdict) {
	p := releasename.Parse(name, releasename.Hints{})
	set := SlotSet{Match: MatchTitle(p, showLibrary), SlotIDs: []int64{1}, Out: true, RuntimeMinutes: 45, Current: cur}
	rel := ReleaseFacts{Name: name, Parse: p, Size: 1200 * mb, Protocol: "torrent", PublishedAt: time.Now().Add(-time.Hour)}
	if mod != nil {
		mod(&rel, &set)
	}
	return rel, Judge(rel, set, rules)
}

func policyCur(name string, rules PickRulesBody) *Current {
	c := CurrentOf(name, 1200*mb, time.Now().Add(-48*time.Hour), rules)
	return &c
}

func TestPolicyRejectRefuses(t *testing.T) {
	_, v := policyJudge("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", GoodEveryday(), func(r *ReleaseFacts, _ *SlotSet) { r.PolicyReject = "vetoed by provider" }, nil)
	if v.Outcome != "refused" || !hasReason(v, "hard.policy_reject") {
		t.Fatalf("want refused by policy: %s", dump(v))
	}
}

func hasReason(v Verdict, code string) bool {
	for _, r := range v.Reasons {
		if r.Code() == code {
			return true
		}
	}
	return false
}

func TestPolicyUpgradeSameStep(t *testing.T) {
	rules := GoodEveryday()
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	_, stock := policyJudge("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", rules, nil, cur)
	if stock.Outcome != "refused" {
		t.Fatalf("stock should refuse an already good-enough file: %s", dump(stock))
	}
	up := func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "better edition" }
	rel, v := policyJudge("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", rules, up, cur)
	if v.Outcome != "chosen" || !hasReason(v, "better.policy_upgrade") {
		t.Fatalf("want policy upgrade: %s", dump(v))
	}
	if !Gains(rel, rules, cur) {
		t.Error("Gains must honor PolicyUpgrade")
	}
	stockRel := rel
	stockRel.PolicyUpgrade = ""
	if Gains(stockRel, rules, cur) {
		t.Error("stock Gains must not gain here")
	}
}

func TestPolicyUpgradeNeverBelowQuality(t *testing.T) {
	rules := GoodEveryday()
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	up := func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "better edition" }
	rel, v := policyJudge("Copper.Valley.S01E01.720p.WEB.H264-FLUX", rules, up, cur)
	if v.Outcome != "refused" || !hasReason(v, "better.lower_step") {
		t.Fatalf("lower step must stay refused: %s", dump(v))
	}
	if Gains(rel, rules, cur) {
		t.Error("Gains must not gain below the current step")
	}
}

func TestPolicyUpgradeKeepsHardRefusals(t *testing.T) {
	rules := GoodEveryday()
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	name := "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
	for label, mod := range map[string]func(*ReleaseFacts, *SlotSet){
		"turned down": func(r *ReleaseFacts, s *SlotSet) { s.TurnedDown = []string{r.Name} },
		"rejected":    func(r *ReleaseFacts, _ *SlotSet) { r.PolicyReject = "no" },
		"dangerous":   func(r *ReleaseFacts, _ *SlotSet) { r.Dangerous = true },
	} {
		m := mod
		_, v := policyJudge(name, rules, func(r *ReleaseFacts, s *SlotSet) {
			r.PolicyUpgrade = "better edition"
			m(r, s)
		}, cur)
		if v.Outcome != "refused" || hasReason(v, "better.policy_upgrade") {
			t.Errorf("%s: want refused, no upgrade: %s", label, dump(v))
		}
	}
	// A language veto from the current file's better step is kept too.
	frRules := GoodEveryday()
	frRules.Language = LanguageRule{Wanted: []string{"fr"}, FrenchVersions: []string{"VFQ"}}
	vfq := policyCur("Copper.Valley.S01E01.TRUEFRENCH.VFQ.1080p.WEB.H264-QUILL", frRules)
	_, v := policyJudge("Copper.Valley.S01E01.FRENCH.VFF.1080p.WEB.H264-FLUX", frRules, func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "x" }, vfq)
	if v.Outcome != "refused" || hasReason(v, "better.policy_upgrade") {
		t.Errorf("language veto replaced: %s", dump(v))
	}
}

func TestPolicyUpgradeKeepsExistingCopyVetoes(t *testing.T) {
	const candidate = "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
	rules := GoodEveryday()
	rules.Protocol.Prefer, rules.Protocol.First = "usenet", true
	for _, tc := range []struct {
		name, download, protocol, veto string
	}{
		{"same release", "Copper Valley S01E01 1080p WEB H264-FLUX", "torrent", "better.same_release"},
		{"preferred protocol", "", "usenet", "better.preferred_protocol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
			cur.Download, cur.Protocol = tc.download, tc.protocol
			rel, v := policyJudge(candidate, rules, func(r *ReleaseFacts, _ *SlotSet) {
				r.PolicyUpgrade = "better edition"
			}, cur)
			if v.Outcome != "refused" || !hasReason(v, tc.veto) || hasReason(v, "better.policy_upgrade") {
				t.Fatalf("want %s to stay refused: %s", tc.veto, dump(v))
			}
			if Gains(rel, rules, cur) {
				t.Error("pack evaluation counts a vetoed release as an upgrade")
			}
		})
	}
}

func TestPolicyUpgradeNoCurrentStep(t *testing.T) {
	rules := GoodEveryday()
	cur := &Current{Step: "", Points: 0}
	_, v := policyJudge("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", rules, func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "x" }, cur)
	if hasReason(v, "better.policy_upgrade") {
		t.Errorf("unknown current step must not take a policy upgrade: %s", dump(v))
	}
}

func TestRankPolicyPreferOnlyWhenSet(t *testing.T) {
	rules := GoodEveryday()
	mk := func(name string, prio int, prefer bool) (ReleaseFacts, Verdict) {
		return policyJudge(name, rules, func(r *ReleaseFacts, _ *SlotSet) { r.SourcePriority = prio; r.PolicyPrefer = prefer }, nil)
	}
	ra, va := mk("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", 1, false)
	rb, vb := mk("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", 50, true)
	vs := []Verdict{va, vb}
	Rank([]ReleaseFacts{ra, rb}, vs, rules)
	if vs[1].Rank != 1 {
		t.Errorf("preferred release should win: %s | %s", dump(vs[0]), dump(vs[1]))
	}
	rb.PolicyPrefer = false
	vs = []Verdict{va, vb}
	Rank([]ReleaseFacts{ra, rb}, vs, rules)
	if vs[0].Rank != 1 {
		t.Errorf("unset: stock source priority decides: %s", dump(vs[0]))
	}
}

func TestRankPolicyPreferAheadOfQuality(t *testing.T) {
	for _, order := range []string{"quality_then_points", "points_then_quality"} {
		for _, packs := range []bool{false, true} {
			rules := GoodEveryday()
			rules.Order = order
			for i := range rules.Steps {
				rules.Steps[i].Allowed = true
			}
			rules.SizeLimits = nil
			hi, vhi := policyJudge("Copper.Valley.S01E01.2160p.WEB.H265-FLUX", rules, nil, nil)
			lo, vlo := policyJudge("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules, func(r *ReleaseFacts, _ *SlotSet) { r.PolicyPrefer = true }, nil)
			vs := []Verdict{vhi, vlo}
			if packs {
				RankPacksFirst([]ReleaseFacts{hi, lo}, vs, rules)
			} else {
				Rank([]ReleaseFacts{hi, lo}, vs, rules)
			}
			if vs[1].Rank != 1 {
				t.Errorf("%s packs=%v: preferred 1080p must beat 2160p: %s | %s", order, packs, dump(vs[0]), dump(vs[1]))
			}
		}
	}
}

func TestPolicyUpgradeNoHiddenDowngradeUnderEqualSteps(t *testing.T) {
	rules := GoodEveryday()
	rules.EqualSteps = [][]string{{"1080p_web", "720p_web"}}
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	up := func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "x" }
	rel, v := policyJudge("Copper.Valley.S01E01.720p.WEB.H264-FLUX", rules, up, cur)
	if hasReason(v, "better.policy_upgrade") || Gains(rel, rules, cur) {
		t.Errorf("physical downgrade took a policy upgrade: %s", dump(v))
	}
}

func TestCheckPickRulesReleasePolicy(t *testing.T) {
	b := GoodEveryday()
	for id, ok := range map[string]bool{"": true, "review-policy": true, "a1": true, "Bad": false, "-x": false, "a b": false, strings.Repeat("a", 65): false} {
		b.ReleasePolicy = id
		err := CheckPickRules("n", []string{"movie"}, b)
		if (err == nil) != ok {
			t.Errorf("%q: err=%v want ok=%v", id, err, ok)
		}
	}
}

func TestPolicyUpgradeUsesCanonicalLadderNotRuleOrder(t *testing.T) {
	rules := GoodEveryday()
	i, j := stepIndex(rules, "720p_web"), stepIndex(rules, "1080p_web")
	rules.Steps[i], rules.Steps[j] = rules.Steps[j], rules.Steps[i] // 720p_web now listed above 1080p_web
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	up := func(r *ReleaseFacts, _ *SlotSet) { r.PolicyUpgrade = "x" }
	rel, v := policyJudge("Copper.Valley.S01E01.720p.WEB.H264-FLUX", rules, up, cur)
	if hasReason(v, "better.policy_upgrade") {
		t.Errorf("reordered profile authorized a lower quality: %s", dump(v))
	}
	if gains, used := GainsWithPolicy(rel, rules, cur); gains && used {
		t.Error("GainsWithPolicy applied policy to a lower canonical step")
	}
}

func TestGainsWithPolicy(t *testing.T) {
	rules := GoodEveryday()
	cur := policyCur("Copper.Valley.S01E01.1080p.WEB.H264-QUILL", rules)
	name := "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
	rel, _ := policyJudge(name, rules, nil, nil)
	if g, u := GainsWithPolicy(rel, rules, cur); g || u {
		t.Errorf("stock: %v %v", g, u)
	}
	rel.PolicyUpgrade = "x"
	if g, u := GainsWithPolicy(rel, rules, cur); !g || !u {
		t.Errorf("policy: %v %v", g, u)
	}
	// Candidate-level reject is Judge's: the slot gain is unchanged.
	rel.PolicyReject = "no"
	if g, u := GainsWithPolicy(rel, rules, nil); !g || u {
		t.Errorf("reject, no file: %v %v", g, u)
	}
	// A stock gain is not reported as policy-applied.
	rel.PolicyReject = ""
	low := policyCur("Copper.Valley.S01E01.720p.WEB.H264-QUILL", rules)
	if g, u := GainsWithPolicy(rel, rules, low); !g || u {
		t.Errorf("stock gain: %v %v", g, u)
	}
}
