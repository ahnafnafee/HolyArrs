package metadata

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TVDB's remote id search finds a number whichever site it is from. A TMDB id
// is answered only by a show that lists it as a TMDB id, and a show that does
// not is left before its episodes are read.
func TestTVDBShowByTMDBID(t *testing.T) {
	remote := func(id, site string) string { return fmt.Sprintf(`{"id":%q,"sourceName":%q}`, id, site) }
	const tm, mz = "TheMovieDB.com", "TV Maze"
	hits := map[string]string{ // asked number -> the shows TVDB finds, in its order
		"100": "1", "101": "1", "300": "1", "400": "1,2", "3": "3", "500": "4", "600": "9,2", "700": "8,2", "tt0600": "9,2",
	}
	shows := map[string][]string{ // TVDB id -> its ids on other sites
		"1": {remote("100", tm), remote("101", tm), remote("300", mz), remote("400", mz)},
		"2": {remote("400", tm), remote("600", tm)},
		"3": {remote("3", tm)}, // its own TVDB id copied
		"4": {remote("500", tm), remote("500", mz)},
	}
	var episodes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v4")
		switch part := strings.Split(strings.Trim(path, "/"), "/"); {
		case path == "/login":
			_, _ = w.Write([]byte(`{"data":{"token":"t"}}`))
		case strings.HasPrefix(path, "/search/remoteid/"):
			var out []string
			for _, id := range strings.Split(hits[part[2]], ",") {
				out = append(out, `{"series":{"id":`+id+`}}`)
			}
			_, _ = w.Write([]byte(`{"data":[{"movie":{"id":7}},` + strings.Join(out, ",") + `]}`))
		case path == "/series/8/extended":
			w.WriteHeader(http.StatusBadRequest)
		case strings.HasSuffix(path, "/extended") && shows[part[1]] != nil:
			_, _ = w.Write([]byte(`{"data":{"id":` + part[1] + `,"name":"Lab Show","originalLanguage":"eng","remoteIds":[` + strings.Join(shows[part[1]], ",") + `]}}`))
		case strings.Contains(path, "/episodes/"):
			episodes = append(episodes, part[1])
			_, _ = w.Write([]byte(`{"data":{"episodes":[]},"links":{"next":null}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	for _, c := range []struct{ name, tmdb, tvdb string }{
		{"the first of two TMDB ids", "100", "1"},
		{"the second of two TMDB ids", "101", "1"},
		{"a TVmaze id is no TMDB id", "300", ""},
		{"the next hit when the first is another site's", "400", "2"},
		{"a copied TVDB id", "3", ""},
		{"a copied TVmaze id", "500", ""},
		{"the next hit when the first is gone", "600", "2"},
	} {
		episodes = nil
		p := &TVDB{BaseURL: srv.URL + "/v4", Key: func(context.Context) (string, error) { return fakeTVDBKey, nil }, Gap: time.Microsecond}
		s, err := p.Show(context.Background(), "tmdb:"+c.tmdb)
		if c.tvdb == "" {
			if !errors.Is(err, ErrShowNotFound) || len(episodes) > 0 {
				t.Errorf("%s: got %v, %v, episodes read of %v", c.name, s.IDs, err, episodes)
			}
			continue
		}
		if err != nil || s.IDs["tvdb"] != c.tvdb || s.IDs["tmdb"] != c.tmdb {
			t.Errorf("%s: got %v, %v", c.name, s.IDs, err)
		}
		for _, id := range episodes {
			if id != c.tvdb {
				t.Errorf("%s: read the episodes of %s", c.name, id)
			}
		}
	}
	p := &TVDB{BaseURL: srv.URL + "/v4", Key: func(context.Context) (string, error) { return fakeTVDBKey, nil }, Gap: time.Microsecond}
	if s, err := p.Show(context.Background(), "imdb:tt0600"); err != nil || s.IDs["tvdb"] != "2" {
		t.Errorf("IMDb id, first hit gone: got %v, %v", s.IDs, err)
	}
	// A failing answer is no "not found": the lookup says so and stops.
	if s, err := p.Show(context.Background(), "tmdb:700"); err == nil || errors.Is(err, ErrShowNotFound) {
		t.Errorf("a failing hit: got %v, %v", s.IDs, err)
	}
}
