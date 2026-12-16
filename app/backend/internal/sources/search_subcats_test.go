package sources

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// catSite is a Torznab site that matches categories exactly, as some
// trackers' own APIs do: asking for 2000 finds only releases filed under 2000,
// not under its sub-categories. One release is filed under 2030 (Movies/SD).
type catSite struct {
	mu   sync.Mutex
	cats []string // the cat value of each search
}

func (s *catSite) handler(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	if v.Get("t") == "caps" {
		_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,imdbid"/></searching><categories><category id="2000" name="Movies"><subcat id="2030" name="Movies/SD"/><subcat id="2040" name="Movies/HD"/></category><category id="5000" name="TV"><subcat id="5030" name="TV/SD"/></category></categories></caps>`))
		return
	}
	s.mu.Lock()
	s.cats = append(s.cats, v.Get("cat"))
	s.mu.Unlock()
	asked := map[int]bool{}
	for _, c := range strings.Split(v.Get("cat"), ",") {
		n, _ := strconv.Atoi(c)
		asked[n] = true
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`)
	for i, rel := range []struct {
		name string
		cat  int
	}{{"Dune Part Two (2024) WEB-DL 1080p", 2000}, {"Dune Part Two (2024) WEB-DLRip", 2030}} {
		if !asked[rel.cat] {
			continue
		}
		fmt.Fprintf(&b, `<item><title>%s</title><guid>https://site/post/%d</guid><pubDate>%s</pubDate><enclosure url="https://site/get/%d.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="category" value="%d"/><torznab:attr name="seeders" value="40"/><torznab:attr name="imdbid" value="tt15239678"/></item>`,
			rel.name, i, time.Now().UTC().Add(-time.Hour).Format(time.RFC1123Z), i, int64(1500)<<20, rel.cat)
	}
	b.WriteString(`</channel></rss>`)
	_, _ = w.Write([]byte(b.String()))
}

// Asking for a parent category also asks for the sub-categories the Source
// lists under it, as the older apps send the whole movie range: a release
// filed under Movies/SD is found on a site that matches categories exactly.
func TestSearch_ParentCategoryAsksItsSubs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		cats []int
		want int
		cat  string
	}{
		{name: "the default parent adds its subs", cats: []int{2000}, want: 2, cat: "2000,2030,2040"},
		{name: "chosen sub-categories stay as chosen", cats: []int{2040}, want: 0, cat: "2040"},
		{name: "a parent and a chosen sub are not repeated", cats: []int{2000, 2030}, want: 2, cat: "2000,2030,2040"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := &catSite{}
			srv := serve(t, site.handler)
			q := duneQuery()
			q.Categories = tc.cats
			items, _, err := New(Config{URL: srv.URL + "/api", Protocol: "torrent", AllowLocal: true}).search(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			site.mu.Lock()
			first := site.cats[0]
			site.mu.Unlock()
			if len(items) != tc.want || first != tc.cat {
				t.Fatalf("got %d items %v, cat %q", len(items), titles(items), first)
			}
		})
	}
}

func TestWithSubCategories(t *testing.T) {
	t.Parallel()
	caps := []int{2000, 2030, 2040, 5000, 5030, 100001}
	for _, tc := range []struct{ in, want []int }{
		{nil, nil},
		{[]int{2000}, []int{2000, 2030, 2040}},
		{[]int{5000, 2000}, []int{5000, 2000, 5030, 2030, 2040}},
		{[]int{2030}, []int{2030}},
		{[]int{100000}, []int{100000}}, // a site's own numbers have no range
	} {
		if got := withSubCategories(tc.in, caps); !slices.Equal(got, tc.want) {
			t.Errorf("withSubCategories(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
