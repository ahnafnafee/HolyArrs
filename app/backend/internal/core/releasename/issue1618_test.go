package releasename

import "testing"

// #1618: a year in parentheses beside other words, or a year range, ends
// the title like "(2003)" does; UHDRip is not a TV source.
func TestParseParenYearWithWords1618(t *testing.T) {
	cases := []struct {
		name, title string
		year, res   int
		source      string
	}{
		{"La Cosa (The Thing) (Carpenter,1982) (UHD to SDR) (UHDRip - 1080p x264 - ITA DTS 5.1 ENG DTS 5.1 SubITA SubENG).mkv",
			"La Cosa The Thing", 1982, 1080, "bluray"},
		{"Chicago PD (2025-2026).S13.E01.1080p H264 Ita Eng AAC-2.0 sub Ita Eng webrip [binarygrabber].mkv",
			"Chicago PD", 2025, 1080, "web_rip"},
		{"Chicago PD (2025-2026) - Stagione 13 [Completa] 1080p H264 Ita Eng AAC-2.0 sub Ita Eng webrip [binarygrabber]",
			"Chicago PD", 2025, 1080, "web_rip"},
		{"Some Movie (1982, Director Name) 1080p BluRay x264-GRP", "Some Movie", 1982, 1080, "bluray"},
		{"Some.Movie.(Carpenter,1982).1080p.BluRay.x264-GRP", "Some Movie", 1982, 1080, "bluray"},
		{"Some Show (2019–2020) S02E03 1080p WEB-DL", "Some Show", 2019, 1080, "web_dl"},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{})
		if r.Title.Value != c.title || r.Year.Value != c.year || r.Resolution.Value != c.res || r.Source.Value != c.source {
			t.Errorf("%s:\n got title %q year %d res %d source %q\nwant title %q year %d res %d source %q", c.name,
				r.Title.Value, r.Year.Value, r.Resolution.Value, r.Source.Value, c.title, c.year, c.res, c.source)
		}
	}
}

// Brackets with no comma, or with other numbers beside the year, keep the
// reading they had, and a plain "(YYYY)" wins.
func TestParseParenYearLeftAlone1618(t *testing.T) {
	for _, c := range []struct {
		name, title string
		year        int
	}{
		{"The Office (US 2005) S01E01 720p", "The Office US", 2005},
		{"Movie 1982 (Remastered 2019) 1080p BluRay-GRP", "Movie", 1982},
		{"Movie (Remastered, 2019) (1982) 1080p BluRay-GRP", "", 1982},
	} {
		r := Parse(c.name, Hints{})
		if (c.title != "" && r.Title.Value != c.title) || r.Year.Value != c.year {
			t.Errorf("%s: got %q %d, want %q %d", c.name, r.Title.Value, r.Year.Value, c.title, c.year)
		}
	}
	for _, name := range []string{"Daily Show (12 May 2019) 720p", "Daily Show (2019 05 12) 720p"} {
		if r := Parse(name, Hints{}); r.Show == nil || r.Show.AirDate != "2019-05-12" {
			t.Errorf("%s: the air date is lost", name)
		}
	}
}
