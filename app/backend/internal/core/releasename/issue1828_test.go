package releasename

import "testing"

// #1828: Spanish site files put tag brackets between the title and
// "[Cap.SEE]"; the title must stop before them, numbers in it or not.
func TestIssue1828CapEpisodeTitle(t *testing.T) {
	cases := []struct {
		name, title string
		season, ep  int
	}{
		{"Los testamentos [HDTV 720p][Cap.101].mkv", "Los testamentos", 1, 1},
		{"Los testamentos [HDTV 720p][Cap.110].mkv", "Los testamentos", 1, 10},
		{"Los testamentos [HDTV][Cap.1001].mkv", "Los testamentos", 10, 1},
		{"9-1-1 [HDTV 720p][Cap.101].mkv", "9-1-1", 1, 1},
		{"Los 100 [HDTV 720p][Cap.203].mkv", "Los 100", 2, 3},
		{"24 [HDTV][AC3 5.1 Castellano][Cap.801].mkv", "24", 8, 1},
		// The shapes Sonarr reads: a season word before the brackets, a
		// site name after them, a four-digit Cap.
		{"Series Title - Temporada 1 [HDTV 720p][Cap.101][AC3 5.1 Castellano][www.pctnew.ORG]", "Series Title", 1, 1},
		{"Series Title - Temporada 2 [HDTV 720p][Cap.1901][AC3 5.1 Castellano]", "Series Title", 19, 1},
		{"Series - Temporada 1 - [HDTV 1080p][Cap.101](wolfmax4k.com)", "Series", 1, 1},
		{"Series Title [HDTV][Cap.104](website.com).avi", "Series Title", 1, 4},
		// A resolution after the Cap is no second episode.
		{"Los testamentos [Cap.101] 1080p.mkv", "Los testamentos", 1, 1},
		// Cases that must not change.
		{"Los testamentos [Cap.110].mkv", "Los testamentos", 1, 10},
		{"Los.testamentos.S01E10.HDTV.720p720P.SPANISH", "Los testamentos", 1, 10},
		{"Show Name S02E03 [1080p].mkv", "Show Name", 2, 3},
	}
	for _, c := range cases {
		for _, show := range []bool{false, true} {
			r := Parse(c.name, Hints{Show: show})
			if r.Show == nil || r.Title.Value != c.title || len(r.Show.Seasons) != 1 || r.Show.Seasons[0] != c.season || len(r.Show.Episodes) != 1 || r.Show.Episodes[0] != c.ep {
				t.Errorf("%q (show=%v): title %q, numbers %+v; want %q S%02dE%02d", c.name, show, r.Title.Value, r.Show, c.title, c.season, c.ep)
			}
		}
	}
	// "[Cap.111_120]" is episodes 11 to 20; a range into another season is not read as one.
	if r := Parse("Series falls - Temporada 1 [HDTV][Cap.111_120]", Hints{Show: true}); r.Title.Value != "Series falls" || r.Show == nil || len(r.Show.Episodes) != 10 || r.Show.Episodes[9] != 20 {
		t.Errorf("Cap range: title %q, numbers %+v", r.Title.Value, r.Show)
	}
	if r := Parse("Series [HDTV][Cap.110_201]", Hints{Show: true}); r.Show == nil || len(r.Show.Episodes) != 1 || r.Show.Episodes[0] != 10 {
		t.Errorf("Cap range across seasons: %+v", r.Show)
	}
	// A bracket without a tag stays in the title.
	if r := Parse("Show [Kanji] [HDTV][Cap.101]", Hints{}); r.Title.Value != "Show Kanji" {
		t.Errorf("untagged bracket title %q", r.Title.Value)
	}
	// A leading [group] stays the group, not a cut title.
	if r := Parse("[SubsPlease] Frieren - 05 (1080p) [ABCD1234].mkv", Hints{}); r.Title.Value != "Frieren" {
		t.Errorf("anime title %q", r.Title.Value)
	}
}
