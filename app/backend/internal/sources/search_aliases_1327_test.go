package sources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const aliasCapsMovieIMDb = `<caps><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,imdbid"/><tv-search available="yes" supportedParams="q,season,ep,tvdbid"/></searching></caps>`

// #1327: an id answer holds only releases tagged with the id. The dubbed
// release under a wanted-language name is found by words and added; a
// release both searches return is kept once; only the wanted names are
// asked; a Source that asks to slow down keeps the id answer.
func TestIDAnswerAlsoAsksWantedNames(t *testing.T) {
	t.Parallel()
	const english = "The.Martian.2015.1080p.BluRay.x264-GRP"
	const german = "Der.Marsianer.Rettet.Mark.Watney.2015.German.DL.1080p.BluRay.x264-GRP"
	cases := []struct {
		name    string
		q       Query
		wanted  []string
		slow    bool
		want    []string
		asked   int // word searches after the id search
		wantErr bool
	}{
		{name: "movie, German wanted", q: Query{Title: "The Martian", Year: 2015, IMDb: "tt3659388", Aliases: []string{"Seul sur Mars"}},
			wanted: []string{"Der Marsianer Rettet Mark Watney"}, want: []string{english, german}, asked: 1},
		{name: "movie, no wanted language", q: Query{Title: "The Martian", Year: 2015, IMDb: "tt3659388", Aliases: []string{"Der Marsianer Rettet Mark Watney"}},
			want: []string{english}, asked: 0},
		{name: "show, German wanted", q: Query{Title: "The Martian", TV: true, Season: 1, Episode: "1", TVDB: 1, Aliases: []string{"Seul sur Mars"}},
			wanted: []string{"Der Marsianer Rettet Mark Watney"}, want: []string{english, german}, asked: 1},
		{name: "Source slows down", q: Query{Title: "The Martian", Year: 2015, IMDb: "tt3659388"},
			wanted: []string{"Der Marsianer Rettet Mark Watney"}, slow: true, want: []string{english}, asked: 1, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var words []string
			srv := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				v := r.URL.Query()
				if v.Get("t") == "caps" {
					_, _ = w.Write([]byte(aliasCapsMovieIMDb))
					return
				}
				rel := []string{english}
				if v.Get("imdbid") == "" && v.Get("tvdbid") == "" {
					mu.Lock()
					words = append(words, v.Get("q"))
					mu.Unlock()
					if tc.slow {
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
					if strings.Contains(strings.ToLower(v.Get("q")), "marsianer") {
						rel = append(rel, german)
					}
				}
				fmt.Fprint(w, `<rss><channel>`)
				for _, r := range rel {
					fmt.Fprintf(w, `<item><title>%s</title><guid>%s</guid><link>http://x/%s</link></item>`, r, r, r)
				}
				fmt.Fprint(w, `</channel></rss>`)
			}))
			c := New(Config{URL: srv.URL, Protocol: "usenet", AllowLocal: true})
			q := tc.q
			withWanted(&q, tc.wanted, false)
			items, slowed, err := c.searchNamed(context.Background(), q, maxNameSearches)
			if err != nil {
				t.Fatal(err)
			}
			var se *Error
			if tc.wantErr != (slowed != nil && errors.As(slowed, &se) && se.Kind == KindRateLimited) {
				t.Fatalf("slowed = %v", slowed)
			}
			var got []string
			for _, it := range items {
				got = append(got, it.Title)
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if len(words) != tc.asked {
				t.Fatalf("asked by words %q, want %d", words, tc.asked)
			}
			for _, w := range words {
				if !strings.Contains(w, "marsianer") {
					t.Fatalf("asked a non-wanted name %q", w)
				}
			}
		})
	}
}
