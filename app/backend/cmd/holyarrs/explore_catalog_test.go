package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// route: GET /api/v1/explore/catalog
// The filtered grid: TMDB gets what it can filter, the rest is filtered here.
func TestExploreCatalog(t *testing.T) {
	t.Parallel()
	a, _, f := exploreRig(t)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	base := srv.URL + "/api/v1/explore/catalog"

	got := getJSON(t, base+"?type=movies&with=35&without=18&from=2015-01-01&to=2020-12-31&min=7&sort=score", 200)
	if len(got["items"].([]any)) == 0 || got["next"] != float64(0) {
		t.Fatalf("catalog %v", got)
	}
	for _, want := range []string{"with_genres=35", "without_genres=18", "primary_release_date.gte=2015-01-01", "primary_release_date.lte=2020-12-31",
		"vote_average.gte=7", "vote_count.gte=200", "sort_by=vote_average.desc", "page=1"} {
		if f.asked(want) != 1 {
			t.Fatalf("%s not asked: %v", want, f.urls)
		}
	}

	// Under All a movie genre reads as TV's combined genre, and each picked
	// language is its own list.
	getJSON(t, base+"?with=28&lang=fr,de", 200)
	for _, want := range []string{"with_genres=28&", "with_genres=10759&"} {
		if f.asked(want) != 2 {
			t.Fatalf("%s: %v", want, f.urls)
		}
	}
	if f.asked("with_original_language=fr") != 2 || f.asked("with_original_language=de") != 2 {
		t.Fatalf("languages %v", f.urls)
	}

	// One country of origin, for movies and shows alike.
	getJSON(t, base+"?origin=us", 200)
	if f.asked("discover/movie?") == 0 || f.asked("with_origin_country=US") != 2 {
		t.Fatalf("origin %v", f.urls)
	}

	// On my services: the picked services in the person's region.
	getJSON(t, base+"?type=shows&services=8|337&region=us", 200)
	if f.asked("discover/tv?") == 0 || f.asked("with_watch_providers=8%7C337") != 1 || f.asked("with_watch_monetization_types=flatrate") != 1 || f.asked("watch_region=US") != 1 {
		t.Fatalf("services %v", f.urls)
	}

	// The fake's titles all score 7.5: a ceiling under it leaves nothing.
	none := getJSON(t, base+"?type=movies&max=7", 200)
	if len(none["items"].([]any)) != 0 {
		t.Fatalf("ceiling %v", none)
	}

	for _, bad := range []string{"?type=music", "?sort=x", "?from=2015", "?min=11", "?with=1", "?nolang=russian", "?page=0", "?services=8", "?services=x&region=US", "?origin=usa", "?origin=U1", "?origin=US,GB"} {
		getJSON(t, base+bad, 400)
	}
	for _, u := range f.urls {
		if strings.Contains(u, "vote_average.lte") || strings.Contains(u, "without_original_language") {
			t.Fatalf("asked what the metadata server refuses: %s", u)
		}
	}
}
