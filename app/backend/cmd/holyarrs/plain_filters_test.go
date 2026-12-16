package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// filterTMDB answers discover with titles that carry the asked filters, so
// a test can see which filters reached TMDB, plus one movie in film series 77.
type filterTMDB struct {
	srv  *httptest.Server
	mu   sync.Mutex
	urls []string
}

func newFilterTMDB(t *testing.T) *filterTMDB {
	t.Helper()
	f := &filterTMDB{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.urls = append(f.urls, r.URL.String())
		f.mu.Unlock()
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/genre/movie/list"), strings.HasSuffix(p, "/genre/tv/list"):
			_, _ = w.Write([]byte(`{"genres":[{"id":18,"name":"Drama"},{"id":16,"name":"Animation"},{"id":27,"name":"Horror"},{"id":10751,"name":"Family"}]}`))
		case strings.HasSuffix(p, "/discover/movie"), strings.HasSuffix(p, "/discover/tv"):
			date := r.URL.Query().Get("primary_release_date.gte")
			if date == "" {
				date = r.URL.Query().Get("first_air_date.gte")
			}
			if date == "" {
				date = "2026-01-01"
			}
			base := 2000
			if strings.HasSuffix(p, "/tv") {
				base = 3000
			}
			// One Japanese animation, one Western animation, one drama.
			_, _ = fmt.Fprintf(w, `{"results":[
				{"id":%d,"title":"Anime One","name":"Anime One","release_date":%q,"first_air_date":%q,"genre_ids":[16],"original_language":"ja","popularity":90,"vote_average":8,"vote_count":900},
				{"id":%d,"title":"Toon Two","name":"Toon Two","release_date":%q,"first_air_date":%q,"genre_ids":[16,10751],"original_language":"en","popularity":80,"vote_average":7,"vote_count":900},
				{"id":%d,"title":"Drama Three","name":"Drama Three","release_date":%q,"first_air_date":%q,"genre_ids":[18],"original_language":"en","popularity":70,"vote_average":7.5,"vote_count":900}]}`,
				base+1, date, date, base+2, date, date, base+3, date, date)
		case strings.HasSuffix(p, "/search/movie"):
			_, _ = w.Write([]byte(`{"results":[{"id":9,"title":"Wizard School","release_date":"2001-11-16","genre_ids":[14]}]}`))
		case strings.HasSuffix(p, "/movie/9"):
			_, _ = w.Write([]byte(`{"id":9,"title":"Wizard School","release_date":"2001-11-16","genres":[{"id":14,"name":"Fantasy"}],"belongs_to_collection":{"id":77,"name":"Wizard School Collection"}}`))
		case strings.HasSuffix(p, "/collection/77"):
			_, _ = w.Write([]byte(`{"name":"Wizard School Collection","parts":[
				{"id":21,"title":"Wizard School 3","release_date":"2004-05-31","genre_ids":[14],"vote_count":100,"vote_average":7.9},
				{"id":9,"title":"Wizard School","release_date":"2001-11-16","genre_ids":[14],"vote_count":100,"vote_average":7.6},
				{"id":10,"title":"Wizard School 2","release_date":"2002-11-13","genre_ids":[14],"vote_count":100,"vote_average":7.2}]}`))
		default:
			_, _ = w.Write([]byte(`{"results":[]}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *filterTMDB) provider() *metadata.TMDB {
	return &metadata.TMDB{BaseURL: f.srv.URL + "/3", Access: func(context.Context) (string, error) { return "fake-read-value", nil }, Gap: time.Millisecond}
}

// asked returns the discover calls made so far.
func (f *filterTMDB) asked() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []url.Values
	for _, u := range f.urls {
		if strings.Contains(u, "/discover/") {
			p, _ := url.Parse(u)
			out = append(out, p.Query())
		}
	}
	return out
}

// Search finds titles outside the Library by years, a lowest score and
// kinds left out, typed or set in the Filters sheet, and lists a whole film
// series by name (#1222). Before, words with only years or a score found
// nothing outside the Library.
//
// route: GET /api/v1/search
func TestPlainSearchFiltersFindOutside(t *testing.T) {
	t.Parallel()
	f := newFilterTMDB(t)
	_, s := discoverRig(t, f.provider())
	a := buildHandlers(services{Store: s, Metadata: f.provider(), Version: "test"})
	a.explore.Paced = &engine.Paced{Source: discover.ListerSource{L: f.provider()}, Gap: time.Millisecond}
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	type answer struct {
		Query struct {
			YearFrom  int      `json:"year_from"`
			YearTo    int      `json:"year_to"`
			MinRating float64  `json:"min_rating"`
			Without   []string `json:"without"`
			Series    bool     `json:"series"`
		} `json:"query"`
		More []struct {
			Name string `json:"name"`
			Year int    `json:"year"`
			Kind string `json:"kind"`
		} `json:"more"`
	}
	ask := func(q string) answer {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/search?" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out answer
		if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&out) != nil {
			t.Fatalf("%s: status %d", q, resp.StatusCode)
		}
		return out
	}
	names := func(a answer) []string {
		var n []string
		for _, m := range a.More {
			n = append(n, m.Name)
		}
		return n
	}

	// Years alone: outside titles from that decade, movies and shows.
	got := ask("q=" + url.QueryEscape("movies from the 80s"))
	if got.Query.YearFrom != 1980 || got.Query.YearTo != 1989 || len(got.More) != 3 || got.More[0].Year != 1980 {
		t.Fatalf("80s movies: %+v", got)
	}
	last := f.asked()[len(f.asked())-1]
	if last.Get("primary_release_date.gte") != "1980-01-01" || last.Get("primary_release_date.lte") != "1989-12-31" {
		t.Fatalf("years not sent to TMDB: %v", last)
	}

	// A lone decade is a description too.
	if got = ask("q=80s"); len(got.More) != 6 {
		t.Fatalf("80s alone, both kinds: %v", names(got))
	}

	// Score and left-out kinds, typed.
	got = ask("q=" + url.QueryEscape("80s movies rated 7+ no anime"))
	if got.Query.MinRating != 7 || len(got.Query.Without) != 1 || got.Query.Without[0] != "anime" {
		t.Fatalf("understood as %+v", got.Query)
	}
	if n := names(got); len(n) != 2 || n[0] != "Toon Two" || n[1] != "Drama Three" {
		t.Fatalf("anime left out, other animation kept: %v", n)
	}
	last = f.asked()[len(f.asked())-1]
	if last.Get("vote_average.gte") != "7.0" || last.Get("vote_count.gte") != "50" {
		t.Fatalf("score not sent with a vote floor: %v", last)
	}

	// The same filters from the sheet; the sheet's value wins over the words.
	got = ask("q=&kind=movie&year_from=1972&year_to=1982&min_rating=6&without=animation,kids,bogus")
	if got.Query.YearFrom != 1972 || got.Query.YearTo != 1982 || len(got.Query.Without) != 2 {
		t.Fatalf("sheet filters: %+v", got.Query)
	}
	if n := names(got); len(n) != 1 || n[0] != "Drama Three" {
		t.Fatalf("animation and family left out: %v", n)
	}
	last = f.asked()[len(f.asked())-1]
	if last.Get("without_genres") != "10751,16" || !strings.HasSuffix(last.Get("primary_release_date.lte"), "1982-12-31") {
		t.Fatalf("left-out genres not sent: %v", last)
	}
	if got = ask("q=" + url.QueryEscape("movies from 1990") + "&year_from=1972&year_to=1982"); got.Query.YearFrom != 1972 {
		t.Fatalf("sheet years win: %+v", got.Query)
	}

	// Genres to include and leave out, and a score range, from the sheet.
	got = ask("q=&kind=movie&genres=drama,bogus")
	if n := names(got); len(n) != 1 || n[0] != "Drama Three" {
		t.Fatalf("drama only: %v", n)
	}
	if last = f.asked()[len(f.asked())-1]; last.Get("with_genres") != "18" {
		t.Fatalf("genre not sent: %v", last)
	}
	got = ask("q=&kind=movie&genres=anime")
	if n := names(got); len(n) != 1 || n[0] != "Anime One" {
		t.Fatalf("anime only: %v", n)
	}
	if last = f.asked()[len(f.asked())-1]; last.Get("with_original_language") != "ja" || last.Get("with_genres") != "16" {
		t.Fatalf("anime not sent as Japanese animation: %v", last)
	}
	if n := names(ask("q=&kind=movie&genres=animation&without=anime")); len(n) != 1 || n[0] != "Toon Two" {
		t.Fatalf("animation but not anime: %v", n)
	}
	if n := names(ask("q=&kind=movie&without=Drama")); len(n) != 2 || n[0] != "Anime One" {
		t.Fatalf("drama left out: %v", n)
	}
	if n := names(ask("q=&kind=movie&min_rating=6.5&max_rating=7.4")); len(n) != 1 || n[0] != "Toon Two" {
		t.Fatalf("score 6.5 to 7.4: %v", n)
	}
	before := len(f.asked())
	if n := names(ask("q=&kind=movie&genres=reality")); len(n) != 0 || len(f.asked()) != before {
		t.Fatalf("a show-only genre asks no movie list: %v", n)
	}

	// Out-of-range sheet values are ignored, and nothing at all finds nothing.
	if got = ask("q=&year_from=99999&min_rating=42&without=x"); len(got.More) != 0 || got.Query.MinRating != 0 {
		t.Fatalf("odd values: %+v", got)
	}

	// A film series by name, oldest first.
	got = ask("q=" + url.QueryEscape("wizard school collection"))
	if n := names(got); !got.Query.Series || len(n) != 3 || n[0] != "Wizard School" || n[2] != "Wizard School 3" {
		t.Fatalf("series: %v %+v", n, got.Query)
	}
}
