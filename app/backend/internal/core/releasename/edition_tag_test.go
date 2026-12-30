package releasename

import (
	"slices"
	"testing"
)

// #3007: the text inside "{edition-…}" is the edition, and the tag is no
// part of the title, group or other facts.
func TestParseEditionTag(t *testing.T) {
	for name, c := range map[string]struct {
		editions []string
		title    string
		year     int
		group    string
		res      int
	}{
		"Blade Runner (1982) {edition-Final Cut} 1080p BluRay.mkv":                {[]string{"Final Cut"}, "Blade Runner", 1982, "", 1080},
		"Blade Runner {edition-Final Cut} (1982) 1080p BluRay.mkv":                {[]string{"Final Cut"}, "Blade Runner", 1982, "", 1080},
		"Blade Runner (1982) - {edition-Director's Cut}.mkv":                      {[]string{"Director's Cut"}, "Blade Runner", 1982, "", 0},
		"Blade Runner (1982) [Bluray-1080p]-GRP {edition-Workprint}":              {[]string{"Workprint"}, "Blade Runner", 1982, "GRP", 1080},
		"Movie (2010) {tmdb-345} - {Edition-Ultimate Extended Edition} 2160p.mkv": {[]string{"Ultimate Extended Edition"}, "Movie", 2010, "", 2160},
		"Movie (2010) {edition-4K Restoration} 1080p.mkv":                         {[]string{"4K Restoration"}, "Movie", 2010, "", 1080},
		"Movie (2010) Extended {edition-Final Cut} 1080p.mkv":                     {[]string{"Final Cut"}, "Movie", 2010, "", 1080},
		"Movie (2010) {edition-Final Cut} {edition-Final Cut}.mkv":                {[]string{"Final Cut"}, "Movie", 2010, "", 0},
		"Movie (2010) Extended {edition-4K HDR} 1080p.mkv":                        {[]string{"Extended"}, "Movie", 2010, "", 1080},
		"Movie (2010) {edition-Workprint} [Criterion] 1080p.mkv":                  {[]string{"Workprint"}, "Movie", 2010, "", 1080},
		"Movie (2010) [Remux-2160p] {edition-Extended}.mkv":                       {[]string{"Extended"}, "Movie", 2010, "", 2160},
		"Movie (2010) [WEBDL-1080p] {edition-Extended}.mkv":                       {[]string{"Extended"}, "Movie", 2010, "", 1080},
		"Movie (2010) [Bluray-1080p]":                                             {nil, "Movie", 2010, "", 1080},
		"Movie (2010) 1080p BluRay [x264-GRP] {edition-Extended}":                 {[]string{"Extended"}, "Movie", 2010, "x264-GRP", 1080},
		"Movie (2010) Extended {edition-} 1080p.mkv":                              {[]string{"Extended"}, "Movie", 2010, "", 1080},
	} {
		p := Parse(name, Hints{})
		if !slices.Equal(p.Edition, c.editions) || p.Title.Value != c.title || p.Year.Value != c.year || p.Group.Value != c.group || p.Resolution.Value != c.res || p.Original != name {
			t.Errorf("%q: edition %v title %q year %d group %q res %d original %q", name, p.Edition, p.Title.Value, p.Year.Value, p.Group.Value, p.Resolution.Value, p.Original)
		}
	}
	p := Parse("Show (2019) - S01E02 - Pilot {edition-Extended} WEBDL-1080p.mkv", Hints{})
	if p.Show == nil || p.Title.Value != "Show" || !slices.Equal(p.Edition, []string{"Extended"}) {
		t.Errorf("show: %q %v %+v", p.Title.Value, p.Edition, p.Show)
	}
	// A last bracket that is one tag with a hyphen stays a tag.
	for n, source := range map[string]string{"Heat (1995) 1080p [Blu-ray]": "bluray", "Heat (1995) 1080p [WEB-Rip]": "web_rip", "Heat (1995) 1080p [DVD-R]": "dvd"} {
		if p := Parse(n, Hints{}); p.Source.Value != source || p.Group.Value != "" {
			t.Errorf("%q: source %q group %q", n, p.Source.Value, p.Group.Value)
		}
	}
	// A bare year the tag followed is still the year.
	for _, n := range []string{"Blade Runner 1982 {edition-Final Cut}.mkv", "Blade.Runner.1982.{edition-Final.Cut}", "Blade Runner{edition-Final Cut}1982 1080p.mkv", "Blade Runner 1982 {edition-Final Cut}1080p.mkv"} {
		if p := Parse(n, Hints{}); p.Title.Value != "Blade Runner" || p.Year.Value != 1982 {
			t.Errorf("%q: %q %d", n, p.Title.Value, p.Year.Value)
		}
	}
}
