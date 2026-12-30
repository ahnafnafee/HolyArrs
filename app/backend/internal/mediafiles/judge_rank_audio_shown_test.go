package mediafiles

import (
	"strings"
	"testing"
)

// A Release whose name shows the Version's audio language ranks before one that
// only may hold it, even with fewer points; with no such Release the order is
// unchanged (#2541).
func TestRankAudioLanguageShownFirst(t *testing.T) {
	rels := []ReleaseFacts{{Name: "Title.2019.DUAL.1080p.BluRay-GRP"}, {Name: "Title.2019.ITA.720p.WEB-GRP"}}
	vs := []Verdict{{Passed: true, Step: &StepRef{}, Points: 50, AudioUnsure: true}, {Passed: true, Step: &StepRef{}, Points: 10}}
	Rank(rels, vs, GoodEveryday())
	if vs[1].Rank != 1 || vs[0].Rank != 2 {
		t.Fatalf("ITA should rank first: DUAL %d, ITA %d", vs[0].Rank, vs[1].Rank)
	}
	lost := false
	for _, r := range vs[0].Reasons {
		lost = lost || strings.Contains(r.Detail, "on audio language")
	}
	if !lost {
		t.Fatalf("DUAL lost without the audio language reason: %+v", vs[0].Reasons)
	}

	// No unsure name: points decide as before.
	vs = []Verdict{{Passed: true, Step: &StepRef{}, Points: 50}, {Passed: true, Step: &StepRef{}, Points: 10}}
	Rank(rels, vs, GoodEveryday())
	if vs[0].Rank != 1 {
		t.Fatalf("points should decide: %d %d", vs[0].Rank, vs[1].Rank)
	}

	// Only unsure names: they tie on the key and points decide.
	vs = []Verdict{{Passed: true, Step: &StepRef{}, Points: 10, AudioUnsure: true}, {Passed: true, Step: &StepRef{}, Points: 50, AudioUnsure: true}}
	Rank(rels, vs, GoodEveryday())
	if vs[1].Rank != 1 {
		t.Fatalf("all unsure: points should decide: %d %d", vs[0].Rank, vs[1].Rank)
	}
}
