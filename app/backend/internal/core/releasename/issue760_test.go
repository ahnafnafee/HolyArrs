package releasename

import (
	"slices"
	"testing"
)

// Radarr's remaining languages are read from the name, and a title that
// holds one of the words is kept.
func TestRadarrLanguageSet760(t *testing.T) {
	for name, want := range map[string][]string{
		"Movie.2020.ROMANSH.1080p.WEB-DL-GRP":       {"rm"},
		"Movie.2020.Rumantsch.720p.BluRay.x264-GRP": {"rm"},
		"Movie.2020.Mongolian.1080p.WEB-DL-GRP":     {"mn"},
		"Movie.2020.GEO.1080p.WEB-DL-GRP":           {"ka"},
		"Movie.2020.Georgian.1080p.WEB-DL-GRP":      {"ka"},
		"Movie.2020.JAP.1080p.BluRay.x264-GRP":      {"ja"},
		"Movie.2020.Català.1080p.WEB-DL-GRP":        {"ca"},
		"Movie.2020.TEL.1080p.WEB-DL-GRP":           {"te"},
		"Movie.2020.Romanian.1080p.WEB-DL-GRP":      {"ro"},
		"Movie.2020.1080p.WEB-DL-GRP":               nil,
	} {
		got := Parse(name, Hints{}).Languages
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	for _, c := range []string{"rm", "mn", "ka", "ro", "bg", "fa", "ta", "id"} {
		if !ReadsLanguage(c) {
			t.Errorf("%s not read", c)
		}
	}
	if p := Parse("The.Georgian.Era.2020.1080p.WEB-DL-GRP", Hints{}); len(p.Languages) != 0 {
		t.Errorf("title word read as language: %v", p.Languages)
	}
}
