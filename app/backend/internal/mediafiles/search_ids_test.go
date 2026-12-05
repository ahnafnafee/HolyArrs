package mediafiles

import (
	"fmt"
	"testing"
)

func TestIDTerm(t *testing.T) {
	for term, want := range map[string]string{
		"tmdb:72748":     "tmdb 72748 true",
		" TMDB : 72748 ": "tmdb 72748 true",
		"tmdbid:72748":   "tmdb 72748 true",
		"tvdb:319742":    "tvdb 319742 true",
		"tvdbid:319742":  "tvdb 319742 true",
		"tvmaze:82":      "tvmaze 82 true",
		"imdb:tt4276618": "imdb tt4276618 true",
		"imdbid:TT01":    "imdb tt01 true",
		"imdb:4276618":   "  false", // not an IMDb id
		"tmdb:":          "  false",
		"tmdb:12a":       "  false",
		"tmdb:-1":        "  false",
		"tvdb:1/2":       "  false",
		"netflix:1":      "  false",
		"Strike 2017":    "  false",
		"Mission: 2":     "  false", // a title with a colon stays words
		"":               "  false",
	} {
		k, v, ok := IDTerm(term)
		if got := fmt.Sprint(k, " ", v, " ", ok); got != want {
			t.Errorf("IDTerm(%q) = %q, want %q", term, got, want)
		}
	}
}

func TestYearFirst(t *testing.T) {
	type row struct {
		n string
		y int
	}
	of := func(r row) int { return r.y }
	got := YearFirst([]row{{"a", 2018}, {"b", 2017}, {"c", 1999}, {"d", 2017}}, 2017, of)
	if fmt.Sprint(got) != "[{b 2017} {d 2017} {a 2018} {c 1999}]" {
		t.Fatalf("order %v", got)
	}
	if got := YearFirst([]row{}, 2017, of); len(got) != 0 {
		t.Fatalf("empty %v", got)
	}
}
