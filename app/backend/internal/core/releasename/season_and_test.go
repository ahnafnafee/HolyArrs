package releasename

import (
	"slices"
	"testing"
)

// Two seasons joined by "and" or "&" are both read, and names that only look
// like it stay as they were.
func TestSeasonsJoinedByAnd(t *testing.T) {
	for _, c := range []struct {
		name, title string
		kind        string
		seasons     []int
		episodes    []int
	}{
		{"Copper Valley - S01 and 2 - Mp4 x264 AC3 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 and 2 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 and 02 (2015) 720p", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 and S02 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper.Valley.S01.and.S02.1080p.WEB-DL.H.264-QUILL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 & S02 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01&S02 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 & S03 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 3}, nil},
		{"Copper Valley S01 and 2 WEBRip 1080p", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		{"Copper Valley S01 and 2 [1080p Blu-ray]", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
		// Not a second season.
		{"Copper Valley S01 and 2 - Movies 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}, nil},
		{"Copper Valley S01 and 2 (Movies) 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}, nil},
		// A longer list is read whole.
		{"Copper Valley S01, S02 and S03 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}, nil},
		{"Copper Valley S01 and 2 Specials 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}, nil},
		{"Copper Valley S01 and 12 Episodes 1080p", "Copper Valley", KindSeasonPack, []int{1}, nil},
		{"Copper Valley S01 & 2.0 Audio 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{1}, nil},
		{"Copper Valley S04 & 5.1 Audio 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{4}, nil},
		{"Copper Valley S01 and 1080p Extras", "Copper Valley", KindSeasonPack, []int{1}, nil},
		{"Copper Valley S02 and 1 1080p WEB-DL", "Copper Valley", KindSeasonPack, []int{2}, nil},
		{"Copper and 2 Valleys S01 1080p WEB-DL", "Copper and 2 Valleys", KindSeasonPack, []int{1}, nil},
		{"Copper & Valley S02 1080p WEB-DL", "Copper & Valley", KindSeasonPack, []int{2}, nil},
		// An episode of its own wins.
		{"Copper Valley S01E01 and 2 1080p WEB-DL", "Copper Valley", KindEpisode, []int{1}, []int{1}},
		{"The S1 and S2 Files S03E04 1080p WEB-DL", "The S1 and S2 Files", KindEpisode, []int{3}, []int{4}},
		// Ranges written the other ways.
		{"Copper.Valley.S01-S03.1080p.WEB-DL.H.264-QUILL", "Copper Valley", KindMultiSeason, []int{1, 2, 3}, nil},
		{"Copper Valley S01 S02 1080p WEB-DL", "Copper Valley", KindMultiSeason, []int{1, 2}, nil},
	} {
		for _, show := range []bool{false, true} {
			p := Parse(c.name, Hints{Show: show})
			if p.Show == nil || p.Kind.Value != c.kind || p.Title.Value != c.title || !slices.Equal(p.Show.Seasons, c.seasons) || !slices.Equal(p.Show.Episodes, c.episodes) {
				t.Errorf("%q (show=%v): kind %q title %q numbers %+v; want %q %q %v %v", c.name, show, p.Kind.Value, p.Title.Value, p.Show, c.kind, c.title, c.seasons, c.episodes)
			}
		}
	}
}
