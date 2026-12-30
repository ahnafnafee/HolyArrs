package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// h264_4k matches a 2160p name whose video is H.264, and nothing else.
func TestH264FourKTrait(t *testing.T) {
	cases := map[string]bool{
		"One Piece EP1168 Ancient History The Harley Passed Down by Elbaph 2160p BILI WEB-DL JPN AAC2 0 H 264 MSubs-ToonsHub": true,
		"[ToonsHub] BLEACH Thousand-Year Blood War - S17E17 (JAP 2160p x264 AAC) [Multi-Subs]":                                true,
		"The.Odyssey.2026.2160p.SDR.AVC.IMAX.BluRay.DTS-HD.MA.5.1-KAY.mkv":                                                    true,
		"One Piece EP1168 Ancient History The Harley Passed Down by Elbaph 1080p BILI WEB-DL JPN AAC2 0 H 264 MSubs-ToonsHub": false,
		"The.Lantern.Keepers.2021.2160p.WEB-DL.DDP5.1.H.265-QUILL":                                                            false,
		"The.Lantern.Keepers.2021.2160p.WEB-DL.DV.HDR.x265-QUILL":                                                             false,
		"The.Lantern.Keepers.2021.2160p.WEB-DL.AV1-QUILL":                                                                     false,
		// no codec named: nothing to say
		"Click (2006) 2160p 4K BluRay 5 1-LAMA": false,
	}
	for name, want := range cases {
		if got, _ := traitMatches("h264_4k", releasename.Parse(name, releasename.Hints{})); got != want {
			t.Errorf("%s: h264_4k = %v, want %v", name, got, want)
		}
	}
}

// Rules that take both 1080p and 4K, with no points of their own (as rules
// brought over from another app can be), pick the scaled-up 4K copy, because
// 4K web ranks over 1080p web. The trait stops it, as points or under Never,
// and keeps the 1080p H.264 copy that the plain h264 trait would refuse too.
func TestH264FourKLetsThe1080pCopyWin(t *testing.T) {
	const (
		fake = "Copper.Valley.S01E01.2160p.BILI.WEB-DL.AAC2.0.H.264-ToonsHub"
		good = "Copper.Valley.S01E01.1080p.BILI.WEB-DL.AAC2.0.H.264-ToonsHub"
		real = "Copper.Valley.S01E01.2160p.BILI.WEB-DL.AAC2.0.H.265-ToonsHub"
	)
	both := func(change func(*PickRulesBody)) PickRulesBody {
		r := FourK()
		r.Traits, r.SizeLimits, r.Language = nil, nil, LanguageRule{Wanted: []string{}}
		for i, s := range r.Steps {
			r.Steps[i].Allowed = s.Quality == "1080p_web" || s.Quality == "2160p_web"
		}
		if change != nil {
			change(&r)
		}
		return r
	}
	first := func(rules PickRulesBody, names ...string) string {
		rels, vs := make([]ReleaseFacts, len(names)), make([]Verdict, len(names))
		for i, n := range names {
			rels[i], vs[i] = policyJudge(n, rules, nil, nil)
		}
		Rank(rels, vs, rules)
		for i, v := range vs {
			if v.Passed && v.Rank == 1 {
				return names[i]
			}
		}
		return ""
	}
	points := both(func(r *PickRulesBody) { r.Traits = []TraitPoints{{Trait: "h264_4k", Points: -100}} })
	// Rules from another app may allow a total this low; points then only
	// lower the 4K copy's score, and its step still ranks first.
	low := both(func(r *PickRulesBody) { r.Traits, r.MinPoints = []TraitPoints{{Trait: "h264_4k", Points: -100}}, -1000 })
	never := both(func(r *PickRulesBody) { r.Never, r.MinPoints = append(r.Never, "h264_4k"), -1000 })
	plain := both(func(r *PickRulesBody) { r.Never = append(r.Never, "h264") })
	for _, c := range []struct {
		what  string
		rules PickRulesBody
		names []string
		want  string
	}{
		{"no trait: 4K ranks over 1080p", both(nil), []string{good, fake}, fake},
		{"minus points", points, []string{good, fake}, good},
		{"minus points over a very low minimum", low, []string{good, fake}, fake},
		{"under Never, the same low minimum", never, []string{good, fake}, good},
		{"a real 4K copy still wins", points, []string{good, fake, real}, real},
		{"the plain h264 trait refuses both", plain, []string{good, fake}, ""},
	} {
		if got := first(c.rules, c.names...); got != c.want {
			t.Errorf("%s: picked %q, want %q", c.what, got, c.want)
		}
	}
}

// A file in the Library is judged by the codec its inspection read, not by
// what its name claims.
func TestH264FourKUsesTheInspectedCodec(t *testing.T) {
	for _, c := range []struct {
		name, codec string
		want        bool
	}{
		{"The.Lantern.Keepers.2021.2160p.WEB-DL.x264-QUILL", "hevc", false},
		{"The.Lantern.Keepers.2021.2160p.WEB-DL.x265-QUILL", "h264", true},
		{"The.Lantern.Keepers.2021.2160p.WEB-DL-QUILL", "h264", true},
	} {
		p := releasename.Parse(withInspectedFacts(c.name, map[string]any{"video_codec": c.codec}), releasename.Hints{})
		if got, _ := traitMatches("h264_4k", p); got != c.want {
			t.Errorf("%s inspected as %s: h264_4k = %v, want %v", c.name, c.codec, got, c.want)
		}
	}
}

// A profile can refuse H.264 4K outright by listing the trait under Never.
func TestH264FourKInNever(t *testing.T) {
	rules := FourK()
	rules.Never = append(rules.Never, "h264_4k")
	if err := CheckPickRules("Mine", []string{"show"}, rules); err != nil {
		t.Fatalf("h264_4k is not a trait Pick rules take: %v", err)
	}
}
