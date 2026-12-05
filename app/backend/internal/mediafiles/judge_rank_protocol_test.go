package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Two Releases on protocols that are not the preferred one tie on protocol,
// so a later step (here Source priority) decides between them, while the
// preferred protocol still wins.
func TestRankNonPreferredProtocolsTie(t *testing.T) {
	b := GoodEveryday()
	b.Protocol.Prefer = "usenet"
	step := &StepRef{Index: 0}
	verdicts := func(n int) []Verdict {
		vs := make([]Verdict, n)
		for i := range vs {
			vs[i] = Verdict{Passed: true, Step: step}
		}
		return vs
	}
	for _, rels := range [][]ReleaseFacts{
		{{Protocol: "torrent", SourcePriority: 25}, {Protocol: "soulseek", SourcePriority: 10}},
		{{Protocol: "soulseek", SourcePriority: 10}, {Protocol: "torrent", SourcePriority: 25}},
	} {
		vs := verdicts(2)
		Rank(rels, vs, b)
		for i, r := range rels {
			if r.Protocol == "soulseek" && vs[i].Rank != 1 {
				t.Errorf("non-preferred protocols did not tie: %+v", vs)
			}
		}
	}
	rels := []ReleaseFacts{{Protocol: "soulseek", SourcePriority: 1}, {Protocol: "usenet", SourcePriority: 50}, {Protocol: "torrent", SourcePriority: 1}}
	vs := verdicts(3)
	Rank(rels, vs, b)
	if vs[1].Rank != 1 {
		t.Errorf("preferred protocol lost: %+v", vs)
	}
}

// With Protocol first, a Usenet Release beats a torrent with more points
// and a higher step; without it, points and quality decide as before.
func TestRankProtocolFirst(t *testing.T) {
	b := GoodEveryday()
	b.Protocol.Prefer = "usenet"
	rels := []ReleaseFacts{{Name: "torrent", Protocol: "torrent"}, {Name: "usenet", Protocol: "usenet"}}
	for _, first := range []bool{false, true} {
		b.Protocol.First = first
		vs := []Verdict{{Passed: true, Step: &StepRef{Index: 1}, Points: 500}, {Passed: true, Step: &StepRef{Index: 0}, Points: 10}}
		Rank(rels, vs, b)
		winner := 0
		if first {
			winner = 1
		}
		if vs[winner].Rank != 1 {
			t.Errorf("first=%v: %s did not win: %+v", first, rels[winner].Name, vs)
		}
	}
}

// With Protocol first, a file that came on the preferred protocol is not
// replaced by a Release on another one, so the torrent that lost the rank
// is not grabbed as an upgrade once the Usenet copy is in. Files from the
// other protocol, or from before the protocol was stored, upgrade as before.
func TestBetterProtocolFirst(t *testing.T) {
	cases := []struct {
		name            string
		first           bool
		prefer, cur, on string
		refused         bool
	}{
		{"preferred file kept", true, "usenet", "usenet", "torrent", true},
		{"switch off", false, "usenet", "usenet", "torrent", false},
		{"file protocol not known", true, "usenet", "", "torrent", false},
		{"fallback file upgrades", true, "usenet", "torrent", "torrent", false},
		{"preferred upgrade", true, "usenet", "usenet", "usenet", false},
		{"prefer either", true, "either", "usenet", "torrent", false},
		{"torrent preferred", true, "torrent", "torrent", "usenet", true},
		{"plugin type is not preferred", true, "usenet", "usenet", "soulseek", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rules := GoodEveryday()
			rules.Protocol.Prefer, rules.Protocol.First = tc.prefer, tc.first
			rel := release(row{Name: "The.Lantern.Keepers.2021.1080p.WEB-DL.H.265-QUILL"})
			rel.Protocol = tc.on
			cur := &Current{Step: "720p_web", Points: 5, Protocol: tc.cur}
			v := Judge(rel, setFor(t, rel, cur), rules)
			got := slices.Contains(codes(v, "fail"), "better.preferred_protocol")
			if got != tc.refused {
				t.Errorf("refused=%v, want %v: %+v", got, tc.refused, v.Reasons)
			}
			if !tc.refused && !v.Passed {
				t.Errorf("did not pass: %+v", v.Reasons)
			}
		})
	}
}

// A wanted language (during its wait) and normal audio still rank above
// Protocol first; a season pack (packs first) does not.
func TestRankProtocolFirstOrder(t *testing.T) {
	b := GoodEveryday()
	b.Protocol.Prefer, b.Protocol.First = "usenet", true
	b.Language.WaitDays = 3
	pass := func() []Verdict {
		return []Verdict{{Passed: true, Step: &StepRef{Index: 0}}, {Passed: true, Step: &StepRef{Index: 0}}}
	}
	rels := []ReleaseFacts{{Name: "u", Protocol: "usenet"}, {Name: "t", Protocol: "torrent"}}
	vs := pass()
	vs[0].originalOnly = true
	Rank(rels, vs, b)
	if vs[1].Rank != 1 {
		t.Errorf("wanted language lost to protocol: %+v", vs)
	}
	ad := releasename.Parse("Show.S01E01.1080p.WEB-DL.AD.H.264-GRP", releasename.Hints{Show: true})
	if !ad.Has("audio_description") {
		t.Skip("parser does not read AD here")
	}
	rels = []ReleaseFacts{{Name: "u", Protocol: "usenet", Parse: ad}, {Name: "t", Protocol: "torrent"}}
	vs = pass()
	Rank(rels, vs, b)
	if vs[1].Rank != 1 {
		t.Errorf("normal audio lost to protocol: %+v", vs)
	}
	pack := releasename.Parse("Show.S01.1080p.WEB-DL.H.264-GRP", releasename.Hints{Show: true})
	one := releasename.Parse("Show.S01E01.1080p.WEB-DL.H.264-GRP", releasename.Hints{Show: true})
	rels = []ReleaseFacts{{Name: "t", Protocol: "torrent", Parse: pack}, {Name: "u", Protocol: "usenet", Parse: one}}
	vs = pass()
	RankPacksFirst(rels, vs, b)
	if vs[1].Rank != 1 {
		t.Errorf("pack on the other protocol beat protocol first: %+v", vs)
	}
}
