package releasename

import "testing"

// A resolution between the title and the episode numbers is a tag, not part of the title.
func TestResolutionBeforeEpisode(t *testing.T) {
	for _, c := range []struct {
		in, title       string
		season, ep, res int
	}{
		{"Bachelor_Point_1080P_S01_E02.mp4", "Bachelor Point", 1, 2, 1080},
		{"Bachelor Point 1080p S1E51", "Bachelor Point", 1, 51, 1080},
		{"Bachelor Point 2020 720p S02E05", "Bachelor Point", 2, 5, 720},
		{"Copper Valley S01E02 1080p WEB h264-GRP", "Copper Valley", 1, 2, 1080},
	} {
		p := Parse(c.in, Hints{})
		if p.Title.Value != c.title || p.Resolution.Value != c.res || p.Show == nil || len(p.Show.Episodes) != 1 || p.Show.Episodes[0] != c.ep ||
			len(p.Show.Seasons) != 1 || p.Show.Seasons[0] != c.season {
			t.Errorf("%s: title %q show %+v", c.in, p.Title.Value, p.Show)
		}
	}
}
