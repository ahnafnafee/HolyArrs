package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A small episode whose own name has the word "sample" is no sample clip; one
// that says the word outside the name still is.
func TestJudgeEpisodeNamedSample(t *testing.T) {
	for _, c := range []struct {
		name, episode string
		refused       bool
	}{
		{"Copper.Valley.S01E02.The.Free.Sample.720p.WEB.h264-GRP", "The Free Sample", false},
		{"Copper.Valley.S01E02.The.Free.Sample.720p.WEB.h264-GRP", "", true},
		{"Copper.Valley.S01E02.The.Free.Sample.SAMPLE.720p.WEB.h264-GRP", "The Free Sample", true},
		{"Copper.Valley.S01E01.Sample.720p.WEB.h264-GRP", "Pilot", true},
		{"Copper.Valley.S01E01.Sample.720p.WEB.h264-GRP", "Sample", true},
		{"The.Sample.S01E02.The.Free.Sample.720p.WEB.h264-GRP", "The Free Sample", false},
		{"The.Sample.S01E02.The.Free.Sample.SAMPLE.720p.WEB.h264-GRP", "The Free Sample", true},
	} {
		title := &TitleRef{Name: "Copper Valley", Kind: "show", OriginalLanguage: "en"}
		if strings.HasPrefix(c.name, "The.Sample") {
			title.Name = "The Sample"
		}
		v := Judge(ReleaseFacts{Name: c.name, Parse: releasename.Parse(c.name, releasename.Hints{Show: true}), Size: 120 << 20, Protocol: "torrent"},
			SlotSet{Match: Match{Title: title, Conf: releasename.Sure}, SlotIDs: []int64{1}, RuntimeMinutes: 11, Out: true, EpisodeTitles: []string{c.episode}}, GoodEveryday())
		got := false
		for _, r := range v.Reasons {
			got = got || strings.Contains(r.Rule, "safety:sample")
		}
		if got != c.refused {
			t.Errorf("%s with episode %q: refused as a sample %v", c.name, c.episode, got)
		}
	}
}
