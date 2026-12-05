package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// yearSite is a fake music indexer that filters by year when asked.
type yearSite struct {
	mu     sync.Mutex
	asks   []url.Values
	byYear map[string][]string // year asked ("" = none) -> release names
	params string
}

func (s *yearSite) handler(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	if v.Get("t") == "caps" {
		fmt.Fprintf(w, `<caps><searching><search available="yes" supportedParams="q"/><audio-search available="yes" supportedParams="%s"/></searching><categories><category id="3000" name="Audio"/></categories></caps>`, s.params)
		return
	}
	s.mu.Lock()
	s.asks = append(s.asks, v)
	s.mu.Unlock()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`)
	for i, n := range s.byYear[v.Get("year")] {
		fmt.Fprintf(&b, `<item><title>%s</title><pubDate>%s</pubDate><enclosure url="http://src/%d.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="seeders" value="40"/></item>`,
			n, time.Now().UTC().Add(-time.Hour).Format(time.RFC1123Z), i, int64(400)<<20)
	}
	b.WriteString(`</channel></rss>`)
	_, _ = w.Write([]byte(b.String()))
}

func TestMusicYearNarrowsThenRetries(t *testing.T) {
	t.Parallel()
	orig := "Pink.Floyd-The.Dark.Side.Of.The.Moon-1973-FLAC"
	reissue := "Pink.Floyd-The.Dark.Side.Of.The.Moon-Remastered-2011-FLAC"
	for _, tc := range []struct {
		name   string
		params string
		byYear map[string][]string
		want   []string
		asks   int
	}{
		{"year found: no second ask", "q,artist,album,year", map[string][]string{"1973": {orig}, "": {orig, reissue}}, []string{orig}, 1},
		{"only a reissue with another year: retry without it", "q,artist,album,year", map[string][]string{"": {reissue}}, []string{reissue}, 2},
		{"site without year: one ask, no year", "q,artist,album", map[string][]string{"": {orig, reissue}}, []string{orig, reissue}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := &yearSite{byYear: tc.byYear, params: tc.params}
			srv := serve(t, site.handler)
			q := Query{Music: true, Artist: "Pink Floyd", Album: "The Dark Side of the Moon", Title: "Pink Floyd The Dark Side of the Moon", Year: 1973}
			q.drops = &dropTally{}
			items, _, err := New(Config{URL: srv.URL + "/api", Protocol: "torrent", AllowLocal: true}).search(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, it := range items {
				got = append(got, it.Title)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) || len(site.asks) != tc.asks {
				t.Fatalf("got %v in %d asks %v, want %v in %d", got, len(site.asks), site.asks, tc.want, tc.asks)
			}
			if tc.params == "q,artist,album,year" && site.asks[0].Get("year") != "1973" {
				t.Fatalf("first ask has no year: %v", site.asks[0])
			}
			for _, a := range site.asks[1:] {
				if a.Get("year") != "" {
					t.Fatalf("retry still sends the year: %v", a)
				}
			}
		})
	}
}
