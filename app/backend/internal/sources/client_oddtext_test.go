package sources

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const oddFeed = `<?xml version="1.0" encoding="UTF-8"?><rss><channel>` +
	`<item><title>Movie.2020.2160p%s.BluRay</title><link>http://x/1</link></item>` +
	`<item><title>good</title><link>http://x/2</link></item></channel></rss>`

var oddTexts = []string{"\x01", "\xff", "\uFFFE", "\uFFFF", "&#8;", "&#xFFFE;"}

func TestParseItemsOddTextKeepsEveryRow(t *testing.T) {
	for _, odd := range oddTexts {
		items, err := parseItems([]byte(sprintfFeed(odd)), "torrent")
		if err != nil || len(items) != 2 || items[0].Title != "Movie.2020.2160p.BluRay" || items[1].Title != "good" {
			t.Errorf("%q: %+v %v", odd, items, err)
		}
	}
}

// The same answer read through the real client, search and feed alike.
func TestSearchAndFeedOddTextKeepEveryRow(t *testing.T) {
	for _, odd := range oddTexts {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("t") == "caps" {
				_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/></searching></caps>`))
				return
			}
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write([]byte(sprintfFeed(odd)))
		}))
		c := New(Config{URL: srv.URL, AllowAddr: func(net.IP) bool { return true }})
		got, err := c.Search(context.Background(), Query{Title: "Movie"})
		if err != nil || len(got) != 2 || got[0].Title != "Movie.2020.2160p.BluRay" {
			t.Errorf("search %q: %+v %v", odd, got, err)
		}
		got, err = c.Feed(context.Background(), nil)
		if err != nil || len(got) != 2 {
			t.Errorf("feed %q: %+v %v", odd, got, err)
		}
		srv.Close()
	}
}

func sprintfFeed(odd string) string { return strings.Replace(oddFeed, "%s", odd, 1) }
