package mediafiles

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// The artist page words a ready-made set by its steps (#2209), so searches
// must go by the steps too: "Lossless first" with lossless turned off takes
// no FLAC.
func TestEditedLosslessFirstRefusesFLAC(t *testing.T) {
	rules := LosslessFirst()
	for i, s := range rules.Steps {
		rules.Steps[i].Allowed = s.Quality == "lossy_low"
	}
	rules.GoodEnoughAt = "lossy_low"
	for id, want := range map[string]string{"U01": "refused", "U04": "refused", "U06": "chosen"} {
		name := musicCase(t, id)
		p := releasename.Parse(name, releasename.Hints{Music: true})
		rel := ReleaseFacts{Name: name, Parse: p, Size: 40 << 20, Protocol: "torrent", PublishedAt: time.Now().Add(-time.Hour)}
		v := Judge(rel, SlotSet{Match: MatchTitle(p, musicLib), SlotIDs: []int64{7}, RuntimeMinutes: 45, Out: true}, rules)
		if v.Outcome != want {
			t.Errorf("%s: outcome %s, want %s: %+v", id, v.Outcome, want, v.Reasons)
		}
	}
}

func TestStepsEdited(t *testing.T) {
	for name, shipped := range shippedSets {
		p := PickRules{Name: name, Preset: true, Body: shipped()}
		if StepsEdited(p) {
			t.Errorf("%s reads as edited as shipped", name)
		}
		// Points and sizes do not change which steps it picks.
		p.Body.Traits, p.Body.SizeLimits, p.Body.MinPoints = nil, nil, 50
		if StepsEdited(p) {
			t.Errorf("%s reads as edited after a points change", name)
		}
		p.Body.Steps = []Step{{Quality: p.Body.GoodEnoughAt, Allowed: true}}
		if !StepsEdited(p) {
			t.Errorf("%s with one step does not read as edited", name)
		}
		p.Preset = false
		if StepsEdited(p) {
			t.Errorf("a set of your own named %s reads as edited", name)
		}
	}
	p := PickRules{Name: LosslessFirstName, Preset: true, Body: LosslessFirst()}
	p.Body.GoodEnoughAt = "lossy_high"
	if !StepsEdited(p) {
		t.Error("a new good enough step does not read as edited")
	}
}

// MP3 320 ranked equal to FLAC is good enough, so the set no longer looks for
// FLAC although the same steps are allowed.
func TestStepsEditedByEqualSteps(t *testing.T) {
	p := PickRules{Name: LosslessFirstName, Preset: true, Body: LosslessFirst()}
	p.Body.EqualSteps = [][]string{{"lossy_high", "lossless"}}
	name := musicCase(t, "U04")
	parsed := releasename.Parse(name, releasename.Hints{Music: true})
	rel := ReleaseFacts{Name: name, Parse: parsed, Size: 100 << 20, Protocol: "torrent", PublishedAt: time.Now().Add(-time.Hour)}
	v := Judge(rel, SlotSet{Match: MatchTitle(parsed, musicLib), SlotIDs: []int64{7}, RuntimeMinutes: 45, Out: true}, p.Body)
	if !v.GoodEnough {
		t.Fatalf("MP3 320 is not good enough: %+v", v.Reasons)
	}
	if got := StopsAt(p.Body); got != "lossy_high" || !StepsEdited(p) {
		t.Errorf("stops at %s, edited %v", got, StepsEdited(p))
	}
	// Equal steps above good enough change nothing it says.
	p.Body.EqualSteps = [][]string{{"lossless", "lossless_hires"}}
	if StepsEdited(p) {
		t.Error("equal lossless steps read as edited")
	}
}
