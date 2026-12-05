package main

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A reported case: "Strike 2017", "tmdb:72748" and "tvdb:319742" typed in the
// search field. Strike is a 2017 show; TMDB numbers movies and shows apart,
// so movie 72748 is another title.

// strikeRig has a show Strike (2017) among five newer shows whose names
// hold "Strike 2017", the same for movies, and a movie with TMDB id 72748.
func strikeRig(t *testing.T) *askRig {
	t.Helper()
	r := newShowAskRig(t)
	strike := metadata.Show{Source: "tmdb", Name: "Strike", Year: 2017, IDs: map[string]string{"tmdb": "72748", "tvdb": "319742", "imdb": "tt4276618"}}
	shows := map[string]metadata.Show{"tmdb:72748": strike, "tvdb:319742": strike, "imdb:tt4276618": strike}
	movies := []metadata.Movie{{Name: "Strike", Year: 2017, IDs: map[string]string{"tmdb": "500017"}},
		{Name: "Other Film", Year: 1990, IDs: map[string]string{"tmdb": "72748"}}}
	for i := 1; i <= 5; i++ {
		id := fmt.Sprint(600000 + i)
		shows["tmdb:"+id] = metadata.Show{Source: "tmdb", Name: fmt.Sprintf("Strike 2017 Recap %d", i), Year: 2018, IDs: map[string]string{"tmdb": id}}
		movies = append(movies, metadata.Movie{Name: fmt.Sprintf("Strike 2017 Recap %d", i), Year: 2018, IDs: map[string]string{"tmdb": id}})
	}
	r.asks.Library.Shows = metadata.ShowSources{"tmdb": &fakeShowSource{shows: shows}}
	// The lookup routes hold the rig's metadata from the start: add to it.
	md := r.api.s.Metadata.(*metadata.Static)
	md.Movies = append(md.Movies, movies...)
	return r
}

func hasRow(a suggestAnswer, kind, name, tmdb string) bool {
	for _, it := range a.Items {
		if it.Kind == kind && it.Name == name && (tmdb == "" || it.TMDB == tmdb) {
			return true
		}
	}
	return false
}

// route: GET /api/v1/search/suggest
func TestSuggestFindsStrikeByYearAndID(t *testing.T) {
	t.Parallel()
	r := strikeRig(t)
	get := func(q string) suggestAnswer {
		return suggestOf(t, r.owner.call("GET", "/api/v1/search/suggest?q="+q+"&kind=all", "", 200))
	}
	// The year is taken off the words: Strike of 2017 beats five rows that
	// only hold the words.
	got := get("Strike+2017")
	if !hasRow(got, "show", "Strike", "72748") || !hasRow(got, "movie", "Strike", "500017") {
		t.Fatalf("Strike 2017: %+v", got.Items)
	}
	if got.Items[0].Name != "Strike" {
		t.Fatalf("Strike 2017 first row: %+v", got.Items[0])
	}
	// A TMDB id finds the show and the movie with that number.
	got = get("tmdb:72748")
	if !hasRow(got, "show", "Strike", "72748") || !hasRow(got, "movie", "Other Film", "72748") {
		t.Fatalf("tmdb:72748: %+v", got.Items)
	}
	// TVDB ids are shows: the show, no movie. The older apps' spelling too.
	for _, q := range []string{"tvdb:319742", "TVDBID:319742", "imdb:tt4276618"} {
		got = get(q)
		if !hasRow(got, "show", "Strike", "72748") {
			t.Fatalf("%s: %+v", q, got.Items)
		}
		for _, it := range got.Items {
			if it.Kind != "show" {
				t.Fatalf("%s found more than the show: %+v", q, it)
			}
		}
	}
	// An unknown id finds nothing, and says so plainly.
	if got = get("tvdb:1"); len(got.Items) != 0 {
		t.Fatalf("tvdb:1: %+v", got.Items)
	}
}

// route: GET /api/v1/titles/lookup
// route: GET /api/v1/shows/lookup
func TestLookupsTakeEveryIDSpelling(t *testing.T) {
	t.Parallel()
	r := strikeRig(t)
	movies := func(term string) []string {
		var x struct {
			Movies []struct {
				Name string `json:"name"`
			} `json:"movies"`
		}
		_ = json.Unmarshal(r.owner.call("GET", "/api/v1/titles/lookup?term="+term, "", 200), &x)
		out := []string{}
		for _, m := range x.Movies {
			out = append(out, m.Name)
		}
		return out
	}
	for term, want := range map[string]string{"tmdb:72748": "[Other Film]", "tmdbid:72748": "[Other Film]", "tvdb:319742": "[]", "tvmaze:1": "[]"} {
		if got := fmt.Sprint(movies(term)); got != want {
			t.Errorf("movie lookup %s = %s, want %s", term, got, want)
		}
	}
	if got := movies("Strike+2017"); len(got) == 0 || got[0] != "Strike" {
		t.Errorf("movie lookup Strike 2017 = %v", got)
	}
	for _, term := range []string{"tvdb:319742", "tvdbid:319742", "tmdb:72748"} {
		var look struct {
			Shows []showResult `json:"shows"`
		}
		_ = json.Unmarshal(r.owner.call("GET", "/api/v1/shows/lookup?term="+term, "", 200), &look)
		if len(look.Shows) != 1 || look.Shows[0].Name != "Strike" {
			t.Errorf("show lookup %s: %+v", term, look.Shows)
		}
	}
	var look struct {
		Shows []showResult `json:"shows"`
	}
	_ = json.Unmarshal(r.owner.call("GET", "/api/v1/shows/lookup?term=Strike+2017", "", 200), &look)
	if len(look.Shows) == 0 || look.Shows[0].Name != "Strike" {
		t.Errorf("show lookup Strike 2017: %+v", look.Shows)
	}
}
