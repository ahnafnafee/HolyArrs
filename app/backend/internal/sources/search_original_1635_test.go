package sources

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1635: a search always asks the title's original name too, as written,
// whatever the Title language and the Version's audio languages are. It takes
// no place from the names asked before.
func TestSearchAsksOriginalName(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	for _, c := range []struct {
		name, title, lang string
		texts             map[string]string
		aliases, audio    []string
		want              []string
	}{
		{"cyrillic, no settings", "Ski Resort", "ru", map[string]string{"original": "Горнолыжка"},
			[]string{"Горнолыжка", "Gornolyzhka"}, nil, []string{"горнолыжка", "gornolyzhka"}},
		{"texts kept before the original key", "Ski Resort", "ru", map[string]string{"ru": "Горнолыжка"},
			[]string{"Горнолыжка", "Gornolyzhka"}, nil, []string{"горнолыжка", "gornolyzhka"}},
		{"Latin original asks no extra name", "Untouchable", "fr", map[string]string{"original": "Intouchables"},
			[]string{"Intouchables", "Amigos"}, nil, []string{"intouchables"}},
		{"keeps both audio languages", "Ski Resort", "ru", map[string]string{"original": "Горнолыжка", "fr": "Station de ski", "de": "Skiort", "en": "The Slopes"},
			[]string{"Gornolyzhka"}, []string{"fr", "de"}, []string{"slopes", "горнолыжка", "station de ski", "skiort"}},
		{"original already wanted", "Ski Resort", "ru", map[string]string{"original": "Горнолыжка", "ru": "Горнолыжка"},
			[]string{"Gornolyzhka"}, []string{"ru"}, []string{"горнолыжка"}},
		{"English original", "Dark", "en", map[string]string{"original": "Other"}, nil, nil, nil},
		{"same as the title", "Dark", "de", map[string]string{"original": "Dark"}, nil, nil, nil},
	} {
		mediafiles.TitleNamer = func(_, _, lang string) string { return c.texts[lang] }
		for _, kind := range []string{"movie", "show"} {
			ti := mediafiles.Title{Kind: kind, Name: c.title, OriginalLanguage: &c.lang, Aliases: c.aliases,
				SourceIDs: map[string]string{"tmdb": "1"}}
			q := Query{Title: ti.Name, Aliases: ti.Aliases, other: nameAsk{n: nameSearches(ti, false)}}
			(&Searcher{}).addNames(context.Background(), &q, ti, c.audio)
			got := otherNameTextsScript(q.Title, q.Aliases, q.other.n, q.other.script)
			if !slices.Equal(got, c.want) {
				t.Errorf("%s (%s): asks %q, want %q", c.name, kind, got, c.want)
			}
		}
	}
}

// #1635 both halves: with no Title language and no audio languages set, a
// word-only Cyrillic site that lists the show only under its original name
// is asked it, and the release it returns is tied back to the show.
func TestOriginalNameFoundAndMatchedOnWordOnlySite(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	mediafiles.TitleNamer = func(_, _, lang string) string { return map[string]string{"original": "Горнолыжка"}[lang] }
	const rel = "Горнолыжка (1 сезон: 1-8 серии из 8) / 2024 / WEB-DL (1080p)"
	var qs []string
	srv := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		if v.Get("t") == "caps" {
			_, _ = w.Write([]byte(aliasCapsText))
			return
		}
		qs = append(qs, v.Get("q"))
		if !strings.Contains(v.Get("q"), "горнолыжка") {
			_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
			return
		}
		fmt.Fprintf(w, `<rss><channel><item><title>%s</title><guid>g</guid><link>magnet:?xt=urn:btih:%040d</link></item></channel></rss>`, rel, 1)
	}))
	lang, year := "ru", 2024
	ti := mediafiles.Title{ID: 7, Kind: "show", Name: "Ski Resort", Year: &year, OriginalLanguage: &lang,
		Aliases: []string{"Горнолыжка", "Gornolyzhka"}, SourceIDs: map[string]string{"tmdb": "1"}}
	q := Query{Title: ti.Name, TV: true, Season: 1, Aliases: ti.Aliases, other: nameAsk{n: nameSearches(ti, false)}}
	(&Searcher{}).addNames(context.Background(), &q, ti, nil)
	c := New(Config{URL: srv.URL, Protocol: "torrent", AllowLocal: true})
	items, _, err := c.searchNamed(context.Background(), q, q.other.n)
	if err != nil || len(items) != 1 || items[0].Title != rel {
		t.Fatalf("want the Cyrillic release, asked %q, got %+v (%v)", qs, items, err)
	}
	p := releasename.Parse(rel, releasename.Hints{Show: true})
	m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{{ID: 7, Name: ti.Name, Aliases: ti.Aliases, Kind: "show", Year: year}})
	if m.Title == nil || m.Title.ID != 7 {
		t.Fatalf("release not tied to the show: %+v", m)
	}
}
