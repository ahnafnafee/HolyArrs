package mediafiles

import (
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func keepRules(order string, keep ...string) PickRulesBody {
	return PickRulesBody{
		Steps:        []Step{{Quality: "1080p_remux", Allowed: true}, {Quality: "2160p_web", Allowed: true}},
		GoodEnoughAt: "2160p_web",
		Order:        order,
		Keep:         keep,
	}
}

// A higher step must not replace a file that has a kept trait the Release lacks (#1577).
func TestKeepTrait(t *testing.T) {
	owned := "Some.Movie.2020.1080p.BluRay.REMUX.TrueHD.Atmos.7.1-GRP"
	plain := "Some.Movie.2020.2160p.WEB-DL.DDP5.1.H.265-GRP"
	atmos := "Some.Movie.2020.2160p.WEB-DL.DDP5.1.Atmos.H.265-GRP"
	for _, c := range []struct {
		name, owned, release, order string
		keep                        []string
		want                        bool
	}{
		{"no keep list", owned, plain, "quality_then_points", nil, true},
		{"lacks the kept trait", owned, plain, "quality_then_points", []string{"atmos"}, false},
		{"points first", owned, plain, "points_then_quality", []string{"atmos"}, false},
		{"has the kept trait", owned, atmos, "quality_then_points", []string{"atmos"}, true},
		{"file never had it", owned, plain, "quality_then_points", []string{"dv"}, true},
		{"one of two lost", owned, atmos, "quality_then_points", []string{"atmos", "truehd_audio"}, false},
	} {
		rules := keepRules(c.order, c.keep...)
		cur := CurrentOf(c.owned, 0, time.Time{}, rules)
		rel := ReleaseFacts{Name: c.release, Parse: releasename.Parse(c.release, hintsFor(rules))}
		if got := Gains(rel, rules, &cur); got != c.want {
			t.Errorf("%s: Gains = %v, want %v", c.name, got, c.want)
		}
		v := Judge(rel, SlotSet{Match: Match{Title: &TitleRef{Name: "Some Movie", Year: 2020}, Conf: releasename.Sure},
			SlotIDs: []int64{1}, Out: true, Current: &cur}, rules)
		refused := false
		for _, r := range v.Reasons {
			if r.Code() == "better.keeps_trait" {
				refused = strings.HasPrefix(r.Detail, "keep from the current file: ")
			}
		}
		if v.Passed != c.want || refused == c.want {
			t.Errorf("%s: passed %v, keeps_trait %v, reasons %+v", c.name, v.Passed, refused, v.Reasons)
		}
	}
}

// Keep also wins over a file below its step's smallest size.
func TestKeepTraitOverUnderMin(t *testing.T) {
	rules := keepRules("quality_then_points", "atmos")
	rules.ReplaceUnderMin = true
	rules.SizeLimits = map[string]SizeLimit{"1080p_remux": {Min: 20 << 30, Max: 100 << 30}}
	cur := CurrentOf("Some.Movie.2020.1080p.BluRay.REMUX.Atmos-GRP", 1<<30, time.Time{}, rules)
	name := "Some.Movie.2020.2160p.WEB-DL.DDP5.1-GRP"
	v := Judge(ReleaseFacts{Name: name, Parse: releasename.Parse(name, hintsFor(rules))}, SlotSet{
		Match:   Match{Title: &TitleRef{Name: "Some Movie", Year: 2020}, Conf: releasename.Sure},
		SlotIDs: []int64{1}, Out: true, Current: &cur, RuntimeMinutes: 100}, rules)
	if v.Passed {
		t.Errorf("passed: %+v", v.Reasons)
	}
}

func TestKeepListChecked(t *testing.T) {
	for _, bad := range [][]string{{"nope"}, {"atmos", "atmos"}, {"sample"}} {
		b := GoodEveryday()
		b.Keep = bad
		if err := CheckPickRules("a", []string{"movie"}, b); err == nil {
			t.Errorf("keep %v was accepted", bad)
		}
	}
}

// A pack or album that skips a file for a kept trait names the trait.
func TestGainsWhyNamesKeptTrait(t *testing.T) {
	rules := keepRules("quality_then_points", "atmos")
	cur := CurrentOf("Some.Show.S01E02.1080p.BluRay.REMUX.TrueHD.Atmos.7.1-GRP", 0, time.Time{}, rules)
	pack := "Some.Show.S01.2160p.WEB-DL.DDP5.1.H.265-GRP"
	rel := ReleaseFacts{Name: pack, Parse: releasename.Parse(pack, hintsFor(rules))}
	if got := GainsWhy(rel, rules, &cur); got != "keeps its current file, which has Atmos" {
		t.Fatalf("GainsWhy = %q", got)
	}
	same := CurrentOf(pack, 0, time.Time{}, rules)
	if got := GainsWhy(rel, rules, &same); got != "already has a copy as good" {
		t.Fatalf("same copy: GainsWhy = %q", got)
	}
	off := keepRules("quality_then_points", "atmos")
	off.Steps[1].Allowed = false
	if got := GainsWhy(rel, off, &cur); got != "already has a copy as good" {
		t.Fatalf("step not allowed: GainsWhy = %q", got)
	}
	if got := GainsWhy(rel, keepRules("quality_then_points"), &cur); got != "" {
		t.Fatalf("no keep list: GainsWhy = %q", got)
	}
}

// A trait in both Never and Keep is refused: no Release could replace the file.
func TestKeepAndNeverClash(t *testing.T) {
	b := GoodEveryday()
	b.Never = []string{"atmos"}
	if err := CheckPickRules("x", []string{"movie"}, b); err != nil {
		t.Fatalf("atmos only in Never: %v", err)
	}
	b.Keep = []string{"atmos"}
	if err := CheckPickRules("x", []string{"movie"}, b); err == nil {
		t.Fatal("atmos in both Never and Keep was accepted")
	}
}
