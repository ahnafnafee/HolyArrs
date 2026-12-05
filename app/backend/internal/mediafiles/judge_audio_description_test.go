package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func TestRankPrefersNormalAudio(t *testing.T) {
	for _, title := range []string{"Dune.Part.Two.2024", "Copper.Valley.S01E01", "Copper.Valley.S01"} {
		for _, packsFirst := range []bool{false, true} {
			for _, order := range []string{"quality_then_points", "points_then_quality"} {
				t.Run(title+"/"+order, func(t *testing.T) {
					rules := GoodEveryday()
					rules.Order = order
					names := []string{title + ".1080p.WEB-DL.Audio.Description-GROUP", title + ".720p.WEB-DL-GROUP"}
					rels := make([]ReleaseFacts, len(names))
					for i, name := range names {
						rels[i] = ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{})}
					}
					vs := []Verdict{
						{Passed: true, Step: &StepRef{Index: 8}, Points: 100, SlotIDs: []int64{1}},
						{Passed: true, Step: &StepRef{Index: 5}, SlotIDs: []int64{1}},
					}
					if packsFirst {
						RankPacksFirst(rels, vs, rules)
					} else {
						Rank(rels, vs, rules)
					}
					if vs[1].Rank != 1 || vs[0].Outcome != "passed_over" || !strings.Contains(lastRank(vs[0]), "normal audio preferred") {
						t.Fatalf("normal audio did not win: %+v", vs)
					}
					if !vs[0].Passed {
						t.Fatal("Audio Description should remain eligible for manual selection")
					}
					// Without an eligible normal release, Audio Description remains a fallback.
					vs = []Verdict{{Passed: true, Step: &StepRef{Index: 8}}, {Passed: false}}
					Rank(rels, vs, rules)
					if vs[0].Rank != 1 {
						t.Fatalf("fallback did not rank first: %+v", vs)
					}
				})
			}
		}
	}
}
