package releasename

import (
	"slices"
	"testing"
)

// Seasons listed with "and", "&", "+" or commas are all read, and a bare
// second number counts when the parser knows the word after it.
func TestSeasonLists(t *testing.T) {
	for _, c := range []struct {
		name, title string
		kind        string
		seasons     []int
	}{
		// Longer lists.
		{"Copper Valley S01, S02 and S03 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}},
		{"Copper Valley S01 and S02 and S03 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}},
		{"Copper Valley S01 & S02 & S03 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}},
		{"Copper Valley S01, S02, S04 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 4}},
		{"Copper Valley S01 and 2 and 3 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}},
		{"Copper Valley S01 + S02 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}},
		// The season word.
		{"Copper Valley Season 1 and 2 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley Seasons 1 & 2 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley Season 1 and Season 2 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley Seasons 1, 2 and 3 1080p", "Copper Valley", KindMultiSeason, []int{1, 2, 3}},
		// Any word the parser knows may follow a bare number.
		{"Copper Valley S01 and 2 NF WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley S01 and 2 AMZN 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley S01 and 2 MULTi 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley S01 and 2 German DL 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley S01 and 2 Dual Audio 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley S01 and 2 (2015)", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper.Valley.S01.and.2.1080p.WEB-DL.H.264-QUILL", "Copper Valley", KindMultiSeason, []int{1, 2}},
		{"Copper Valley - S01 and 2 - Mp4 x264 AC3 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}},
		// Still one season.
		{"Copper Valley S01 and 2 Specials 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}},
		{"Copper Valley Season 1 and 2 Specials 1080p", "Copper Valley", KindSeasonPack, []int{1}},
		{"Copper Valley S01 & 2.0 Audio 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}},
		{"Copper Valley S04 & 5.1 Audio 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{4}},
		{"Copper Valley S01, 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}},
		{"Copper Valley S02 & S01 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{2}},
		{"Copper Valley S01 & S01 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}},
		{"Copper Valley S01 and 3 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}},
	} {
		for _, show := range []bool{false, true} {
			p := Parse(c.name, Hints{Show: show})
			if p.Show == nil || p.Kind.Value != c.kind || p.Title.Value != c.title || !slices.Equal(p.Show.Seasons, c.seasons) {
				t.Errorf("%q (show=%v): kind %q title %q numbers %+v; want %q %q %v", c.name, show, p.Kind.Value, p.Title.Value, p.Show, c.kind, c.title, c.seasons)
			}
		}
	}
}
