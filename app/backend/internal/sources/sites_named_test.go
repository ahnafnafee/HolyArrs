package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

func namedCard(t *testing.T, uses, extra string) *cards.Card {
	t.Helper()
	c, err := cards.Parse([]byte(`{"format":2,"uses":"` + uses + `","id":"named-` + uses + `","name":"Named ` + uses + `","about":"Experimental. A made-up site.","languages":["es"],"kinds":["movie","tv","music"],"private":true,
"addresses":["https://named.test"],"sign_in":{"type":"key","name":"API token","where":"My settings, API key"},"pacing":{"gap_ms":500,"per_hour":100,"timeout_ms":5000},"maintainers":["test"]` + extra + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// namedServer answers as a Torznab or Newznab indexer, an rss feed and a UNIT3D tracker, to the key "go+od" alone.
func namedServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/api" && q.Get("t") == "caps":
			// Caps answer anyone, as on many indexers.
			_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/></searching></caps>`))
		case r.URL.Path == "/api" && q.Get("apikey") == "go+od", r.URL.Path == "/feed.xml" && q.Get("pass") == "go+od":
			_, _ = w.Write([]byte(`<rss><channel><item><title>Made Up 2001 1080p</title><link>http://` + r.Host + `/get/1?k=go%2Bod</link></item></channel></rss>`))
		case r.URL.Path == "/api":
			_, _ = w.Write([]byte(`<error code="100" description="Incorrect user credentials"/>`))
		case r.Header.Get("Authorization") == "Bearer go+od" && r.URL.Path == "/api/torrents/7":
			_, _ = w.Write([]byte(`{"attributes":{"download_link":"http://` + r.Host + `/torrent/download/7.rsskey"}}`))
		case r.Header.Get("Authorization") == "Bearer go+od":
			_, _ = w.Write([]byte(`{"data":[{"attributes":{"name":"Made Up 2001 1080p","download_link":"http://` + r.Host + `/torrent/download/7.rsskey","details_link":"http://` + r.Host + `/torrents/7"}}]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A card with uses is added by name with only a key, read by the code of its
// type, and says so when the key is missing or refused.
func TestNamedSites(t *testing.T) {
	srv := namedServer(t)
	for _, s := range []struct{ uses, extra, format, protocol, key string }{
		{"newznab", "", "newznab", "usenet", "go+od"},
		{"torznab", "", "torznab", "torrent", "go+od"},
		{"unit3d", "", "site", "torrent", "go+od"},
		{"rss", `,"feed":"/feed.xml?cat=1&pass={key}"`, "rss", "torrent", "cat=1&pass=go%2Bod"},
	} {
		t.Run(s.uses, func(t *testing.T) {
			card := namedCard(t, s.uses, s.extra)
			restore := cards.UseForTest(map[string]*cards.Card{card.ID: card})
			defer restore()
			site, ok := SiteByID(card.ID)
			if !ok || site.Uses != s.uses || site.KeyName != "API token" || site.KeyWhere == "" || siteCard(card.ID) != nil {
				t.Fatalf("list %+v %v", site, ok)
			}
			in := Input{Name: site.Name, Format: "site", Site: card.ID, URL: site.URL}
			var src domain.Source
			if _, _, err := fill(in, &src, true); !errors.Is(err, ErrSiteKey) {
				t.Fatalf("no key: %v", err)
			}
			in.APIKey, src = " go+od ", domain.Source{}
			key, _, err := fill(in, &src, true)
			if err != nil || key != s.key {
				t.Fatalf("add: key %q, %v", key, err)
			}
			if src.Format != s.format || src.Protocol != s.protocol || !strings.HasPrefix(src.URL, "https://named.test") || strings.Contains(src.URL, "od") ||
				src.Extra[extraNamedSite] != card.ID || src.Limits.GapMS != 500 || src.UseFor.AutoSearch == (s.uses == "rss") || !src.UseFor.Feed {
				t.Fatalf("saved %+v", src)
			}
			// Saved again without a key it keeps its site, type and address.
			before := src
			if _, _, err := fill(Input{Name: "Renamed", Format: src.Format}, &src, false); err != nil || src.Format != before.Format || src.URL != before.URL || src.Extra[extraNamedSite] != card.ID {
				t.Fatalf("change: %+v %v", src, err)
			}
			// A new key alone goes where the first one went.
			if k, _, err := fill(Input{Name: "Renamed", Format: src.Format, APIKey: "new"}, &src, false); err != nil || k != strings.Replace(s.key, key[strings.LastIndex(key, "=")+1:], "new", 1) {
				t.Fatalf("new key: %q %v", k, err)
			}
			if f := siteFacts()[card.ID]; f.About != "A made-up site." || !f.Experimental || !slices.Equal(f.Languages, []string{"es"}) {
				t.Fatalf("facts %+v", f)
			}
			// From here on the card is gone: a saved Source doesn't need it.
			restore()
			cfg, err := ConfigFor(context.Background(), src, nil)
			if err != nil {
				t.Fatal(err)
			}
			cfg.URL, cfg.APIKey, cfg.AllowLocal = strings.Replace(src.URL, "https://named.test", srv.URL, 1), key, true
			cfg.GapMS = 0
			if n, err := New(cfg).Test(context.Background()); err != nil || n != 1 {
				t.Fatalf("test %d %v", n, err)
			}
			if s.uses != "rss" {
				for _, q := range []Query{{Title: "Made Up", Year: 2001}, {TV: true, Title: "Made Up", Season: 1, Episode: "2"}, {Music: true, Artist: "Made", Album: "Up"}} {
					items, err := New(cfg).Search(context.Background(), q)
					if err != nil || len(items) != 1 || items[0].Protocol != s.protocol {
						t.Fatalf("search %+v: %+v %v", q, items, err)
					}
				}
			}
			cfg.APIKey = strings.Replace(key, "go", "ba", 1)
			_, err = New(cfg).Test(context.Background())
			if err == nil || !strings.Contains(Explain(err), "Key or password refused") || strings.Contains(err.Error(), url.QueryEscape("ba+od")) {
				t.Fatalf("refused: %v / %s", err, Explain(err))
			}
		})
	}
}

// A named site that asks for nothing is added without a key, and one that left the list keeps working.
func TestNamedSiteOpenAndGone(t *testing.T) {
	card, err := cards.Parse([]byte(`{"format":2,"uses":"rss","feed":"/new.xml","id":"open-feed","name":"Open","about":"x","languages":["en"],"kinds":["tv"],"private":false,"addresses":["https://open.test"],"sign_in":{"type":"none"},"pacing":{"gap_ms":500,"per_hour":1,"timeout_ms":5000},"maintainers":["t"]}`))
	if err != nil {
		t.Fatal(err)
	}
	restore := cards.UseForTest(map[string]*cards.Card{card.ID: card})
	var src domain.Source
	key, _, err := fill(Input{Name: "Open", Format: "site", Site: card.ID}, &src, true)
	if err != nil || key != "" || src.URL != "https://open.test/new.xml" || !slices.Equal(src.Kinds, []string{"tv"}) {
		t.Fatalf("add %+v %v", src, err)
	}
	// A key typed anyway is not stored: the feed has no place for it.
	for _, isNew := range []bool{true, false} {
		again := src
		in := Input{Name: "Open", Format: "rss", APIKey: "k"}
		if isNew {
			in.Format, in.Site, again = "site", card.ID, domain.Source{}
		}
		if key, _, err := fill(in, &again, isNew); err != nil || key != "" {
			t.Fatalf("key for an open feed: %q %v", key, err)
		}
	}
	restore()
	if _, ok := SiteByID(card.ID); ok {
		t.Fatal("the card is still there")
	}
	if _, _, err := fill(Input{Name: "Still open", Format: "rss"}, &src, false); err != nil || src.URL != "https://open.test/new.xml" {
		t.Fatalf("gone: %+v %v", src, err)
	}
}

// A card with its own reader that later names a type leaves Sources saved
// from it as they are, so a cookie is never sent as a key.
func TestCardThatChangesItsType(t *testing.T) {
	card := namedCard(t, "torznab", "")
	defer cards.UseForTest(map[string]*cards.Card{card.ID: card})()
	src := domain.Source{Name: "Old", Format: "site", Protocol: "torrent", URL: "https://named.test", Extra: map[string]string{extraSiteKind: card.ID}}
	if _, _, err := fill(Input{Name: "Old", Format: "site", Site: card.ID, URL: "https://named.test"}, &src, false); err != nil || src.Format != "site" || src.Extra[extraNamedSite] != "" {
		t.Fatalf("%+v %v", src, err)
	}
	if _, err := New(Config{Format: "site", Site: card.ID, URL: "https://named.test", APIKey: "uid=1"}).Test(context.Background()); err == nil || !strings.Contains(err.Error(), "not on the list") {
		t.Fatal(err)
	}
}
