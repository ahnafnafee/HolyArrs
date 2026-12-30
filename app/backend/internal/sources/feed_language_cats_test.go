package sources

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// A Newznab indexer lists its language sections (5100 TV - DE) as top-level
// categories. A feed asked for 5000 must reach them, as a search does.
func TestFeedWidensToLanguageSections(t *testing.T) {
	var mu sync.Mutex
	var cats []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes"/></searching><categories>` +
				`<category id="5000" name="TV"><subcat id="5030"/></category>` +
				`<category id="5100" name="TV - DE"><subcat id="5130"/></category>` +
				`<category id="2000" name="Movies"/><category id="2100" name="Movies - DE"/></categories></caps>`))
			return
		}
		mu.Lock()
		cats = append(cats, r.URL.Query().Get("cat"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer srv.Close()
	c := New(Config{URL: srv.URL, Format: "newznab", AllowAddr: func(net.IP) bool { return true }})
	if _, err := c.Feed(context.Background(), []int{5000}); err != nil {
		t.Fatal(err)
	}
	if len(cats) != 1 || cats[0] != "5000,5030,5100,5130" {
		t.Fatalf("feed cat = %v", cats)
	}
}

// A caps failure must not break the feed: it goes out as asked.
func TestFeedKeepsCategoriesWhenCapsFail(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			http.Error(w, "no", 500)
			return
		}
		got = r.URL.Query().Get("cat")
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer srv.Close()
	c := New(Config{URL: srv.URL, Format: "newznab", AllowAddr: func(net.IP) bool { return true }})
	if _, err := c.Feed(context.Background(), []int{2000}); err != nil {
		t.Fatal(err)
	}
	if got != "2000" {
		t.Fatalf("cat = %q", got)
	}
}

// One feed read for movies and shows widens both ranges, and caps are asked
// once for the Source, not on every feed read.
func TestFeedWidensBothRangesAndAsksCapsOnce(t *testing.T) {
	var mu sync.Mutex
	var cats []string
	capsHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Query().Get("t") == "caps" {
			capsHits++
			_, _ = w.Write([]byte(`<caps><searching><search available="yes"/></searching><categories>` +
				`<category id="2000"/><category id="2100"><subcat id="2130"/></category>` +
				`<category id="5000"/><category id="5100"/><category id="6000"/><category id="7000"/></categories></caps>`))
			return
		}
		cats = append(cats, r.URL.Query().Get("cat"))
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer srv.Close()
	c := New(Config{URL: srv.URL, Format: "newznab", AllowAddr: func(net.IP) bool { return true }})
	for range 2 {
		if _, err := c.feedProbe(context.Background(), []int{2000, 5000}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if capsHits != 1 || len(cats) != 2 || cats[0] != "2000,5000,2100,2130,5100" || cats[1] != cats[0] {
		t.Fatalf("caps hits %d, feed cat %v", capsHits, cats)
	}
}

// A feed with no categories asks for none, and never reads caps.
func TestFeedWithoutCategoriesSkipsCaps(t *testing.T) {
	capsHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			capsHits++
		}
		if r.URL.Query().Has("cat") {
			t.Errorf("cat sent: %q", r.URL.Query().Get("cat"))
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer srv.Close()
	c := New(Config{URL: srv.URL, Format: "newznab", AllowAddr: func(net.IP) bool { return true }})
	if _, err := c.Feed(context.Background(), nil); err != nil || capsHits != 0 {
		t.Fatalf("caps hits %d err %v", capsHits, err)
	}
}
