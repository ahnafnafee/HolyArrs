package sources

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// tagSite is a Torznab site that tags only some releases with the movie's id,
// as some trackers do: an id search finds the tagged ones, a search by
// words finds every one. Each release has its own guid; two names differ only
// in letter case.
type tagSite struct {
	mu    sync.Mutex
	words int
	fail  bool // the search by words answers 500
}

type tagRel struct {
	guid, name string
	tagged     bool
}

var tagRels = []tagRel{
	{"101", "Dune Part Two (2024) WEB-DLRip-AVC", true},
	{"102", "dune part two (2024) WEB-DLRip", true},
	{"103", "dune part two (2024) WEB-DL [H.264/1080p]", true},
	{"104", "Dune Part Two (2024) WEB-DLRip", false},
	{"105", "Dune Messiah Fan Edit 2025 1080p WEB", false},
}

func (s *tagSite) handler(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	if v.Get("t") == "caps" {
		_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,imdbid,tmdbid"/></searching><categories><category id="2000" name="Movies"/></categories></caps>`))
		return
	}
	byID := v.Get("imdbid") != "" || v.Get("tmdbid") != ""
	if !byID {
		s.mu.Lock()
		s.words++
		fail := s.fail
		s.mu.Unlock()
		if fail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`)
	for _, rel := range tagRels {
		if byID && !rel.tagged {
			continue
		}
		attrs := ""
		if rel.tagged {
			attrs = `<torznab:attr name="imdbid" value="tt15239678"/>`
		}
		fmt.Fprintf(&b, `<item><title>%s</title><guid>https://site/post/%s</guid><pubDate>%s</pubDate><enclosure url="https://site/get/%s.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="seeders" value="40"/>%s</item>`,
			rel.name, rel.guid, time.Now().UTC().Add(-time.Hour).Format(time.RFC1123Z), rel.guid, int64(1500)<<20, attrs)
	}
	b.WriteString(`</channel></rss>`)
	_, _ = w.Write([]byte(b.String()))
}

func (s *tagSite) wordAsks() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.words
}

// A person's search lists every release the site has, tagged with the id or
// not, each once; an automatic search keeps the id answer and asks nothing
// more, as Radarr and Sonarr do.
func TestSearch_HandTopsUpIDAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		hand      bool
		fail      bool
		want      int
		wantWords int
	}{
		{name: "person's search adds the untagged releases", hand: true, want: 5, wantWords: 1},
		{name: "automatic search keeps the id answer", hand: false, want: 3, wantWords: 0},
		{name: "a failing word search keeps the id answer", hand: true, fail: true, want: 3, wantWords: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := &tagSite{fail: tc.fail}
			srv := serve(t, site.handler)
			q := duneQuery()
			q.hand = tc.hand
			items, byID, err := New(Config{URL: srv.URL + "/api", Protocol: "torrent", AllowLocal: true}).search(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != tc.want || site.wordAsks() != tc.wantWords || !byID {
				t.Fatalf("got %d items %v, %d word searches, byID %v", len(items), titles(items), site.wordAsks(), byID)
			}
		})
	}
}

// A person's search keeps a site's search window for the title's own search:
// with no room left, the id answer stands and words are not asked.
func TestSearch_HandTopUpRespectsWindow(t *testing.T) {
	site := &tagSite{}
	srv := serve(t, site.handler)
	q := duneQuery()
	q.hand = true
	c := New(Config{URL: srv.URL + "/api", Protocol: "torrent", AllowLocal: true, PerWindow: 3, Window: time.Hour})
	items, _, err := c.search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || site.wordAsks() != 0 {
		t.Fatalf("got %d items %v, %d word searches", len(items), titles(items), site.wordAsks())
	}
}

// End to end: Check releases lists all four releases of the movie the
// tracker shows (two differ only in letter case) plus the other title's,
// which the judge labels and does not let pass.
func TestReleaseCheck_ListsUntaggedReleases(t *testing.T) {
	site := &tagSite{}
	f := seed(t, serve(t, site.handler).URL+"/api")
	sr := &Searcher{Store: f.s}
	j := runKind(t, f, sr, jobs.KindReleaseCheck, nil, checkParams(t, f))
	if j.State != "done" {
		t.Fatalf("check job %s: %+v", j.State, j.Error)
	}
	views, ok := sr.CheckResult(j.ID)
	if !ok || len(views) != len(tagRels) {
		t.Fatalf("want %d releases, got %d (%v)", len(tagRels), len(views), ok)
	}
	for _, v := range views {
		if v.Name == "Dune Messiah Fan Edit 2025 1080p WEB" && v.Passed {
			t.Error("another title's release should not pass")
		}
	}
}

// The same through a person's search for a Slot: every release is stored and
// listed; an automatic search stores only the id answer.
func TestSearchSlot_HandListsUntaggedReleases(t *testing.T) {
	for _, tc := range []struct {
		hand bool
		want int
	}{{true, len(tagRels)}, {false, 3}} {
		site := &tagSite{}
		f := seed(t, serve(t, site.handler).URL+"/api")
		j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"by_hand": tc.hand, "choose": false})
		if j.State != "done" {
			t.Fatalf("hand %v: job %s %+v", tc.hand, j.State, j.Error)
		}
		if n, _ := j.Result["releases"].(float64); int(n) != tc.want {
			t.Fatalf("hand %v: want %d releases, result %v", tc.hand, tc.want, j.Result)
		}
	}
}
