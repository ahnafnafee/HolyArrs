package releasename

import (
	"slices"
	"testing"
)

// An anime group's second or third version of an episode glues vN to the
// episode number: it is still that episode, with the version as its fix.
func TestEpisodeRevision(t *testing.T) {
	cases := []struct {
		name     string
		season   int
		episodes []int
		absolute []int
		fix      int
	}{
		{"[Grp] Some Show - S01E01v2.mkv", 1, []int{1}, nil, 1},
		{"Some.Show.S01E03v3.1080p.WEB-DL-GRP.mkv", 1, []int{3}, nil, 2},
		{"[Grp] Some Show - 01v2 [1080p].mkv", 0, nil, []int{1}, 1},
		{"[Grp] Some Show - S01E01.mkv", 1, []int{1}, nil, 0},
		{"[Grp] Some Show - E42v2 - Son of Darkness (1080p WEB-DL AAC H 264).mkv", 0, nil, []int{42}, 1},
		{"[Grp] Some Show - Ep42v3 [1080p].mkv", 0, nil, []int{42}, 2},
		{"[Grp] Some Show Episode 42v2 [1080p].mkv", 0, nil, []int{42}, 1},
		{"[Grp] Some Show - E42v1 [1080p].mkv", 0, nil, []int{42}, 0},
		{"[Grp] Some Show - E42 [1080p].mkv", 0, nil, []int{42}, 0},
		{"Some.Show.E05v2.1080p.WEB-DL-GRP.mkv", 1, []int{5}, nil, 1},
		{"Some.Show.E05.1080p.WEB-DL-GRP.mkv", 1, []int{5}, nil, 0},
		{"Some Show Season 2 Episode 5v2 1080p WEB-DL.mkv", 2, []int{5}, nil, 1},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Show: true})
		if r.Title.Value != "Some Show" || r.Show == nil {
			t.Errorf("%s: title %q show %+v", c.name, r.Title.Value, r.Show)
			continue
		}
		if c.absolute != nil {
			if !slices.Equal(r.Show.Absolute, c.absolute) {
				t.Errorf("%s: absolute %v, want %v", c.name, r.Show.Absolute, c.absolute)
			}
		} else if !slices.Equal(r.Show.Seasons, []int{c.season}) || !slices.Equal(r.Show.Episodes, c.episodes) {
			t.Errorf("%s: seasons %v episodes %v, want %d %v", c.name, r.Show.Seasons, r.Show.Episodes, c.season, c.episodes)
		}
		if r.Fix != c.fix {
			t.Errorf("%s: fix %d, want %d", c.name, r.Fix, c.fix)
		}
	}
}
