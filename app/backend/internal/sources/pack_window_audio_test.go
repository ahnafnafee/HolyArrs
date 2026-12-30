package sources

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A DUAL single episode no longer pushes out an ITA season pack for a Version
// that needs Italian; a single that shows the language still does, and an
// unsure pack still loses to any single (#2541).
func TestPackWindowAudioShown(t *testing.T) {
	parse := func(n string) mediafiles.ReleaseFacts {
		return mediafiles.ReleaseFacts{Name: n, Parse: releasename.Parse(n, releasename.Hints{Show: true})}
	}
	for _, c := range []struct {
		hint                     string
		single                   string
		singleUnsure, packUnsure bool
		packPasses               bool
	}{
		{"dual episode, ita pack", "Show.S01E01.DUAL.1080p.WEB-GRP", true, false, true},
		{"ita episode, ita pack", "Show.S01E01.ITA.1080p.WEB-GRP", false, false, false},
		{"dual episode, multi pack", "Show.S01E01.DUAL.1080p.WEB-GRP", true, true, false},
		{"ita episode, multi pack", "Show.S01E01.ITA.1080p.WEB-GRP", false, true, false},
	} {
		rels := []mediafiles.ReleaseFacts{parse(c.single), parse("Show.S01.ITA.1080p.WEB-GRP")}
		vs := []mediafiles.Verdict{
			{Passed: true, SlotIDs: []int64{1}, AudioUnsure: c.singleUnsure},
			{Passed: true, SlotIDs: []int64{1, 2}, AudioUnsure: c.packUnsure},
		}
		packWindow(rels, vs)
		if vs[1].Passed != c.packPasses || !vs[0].Passed {
			t.Errorf("%s: pack passed %v, want %v (single %v)", c.hint, vs[1].Passed, c.packPasses, vs[0].Passed)
		}
	}
}

// Review findings: a readable language shown with an unreadable one needed is
// not unsure; strict keeps a MULTi whose only gap is the original language.
func TestAudioChoiceVerdict_ReviewEdges(t *testing.T) {
	ita := releasename.Parse("Quiet.Harbour.2019.ITA.1080p.WEB.H264-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"it", "sw"}, "en", ita, mediafiles.Verdict{Passed: true}, false); !v.Passed || v.AudioUnsure {
		t.Errorf("ITA with Swahili also needed: passed %v unsure %v", v.Passed, v.AudioUnsure)
	}
	multiEng := releasename.Parse("Quiet.Harbour.2019.MULTi.ENG.1080p.WEB.H264-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"it"}, "it", multiEng, mediafiles.Verdict{Passed: true}, true); !v.Passed {
		t.Errorf("strict MULTi.ENG of an Italian title: refused %+v", v.Reasons)
	}
}
