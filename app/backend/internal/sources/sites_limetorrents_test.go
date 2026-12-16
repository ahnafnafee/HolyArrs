package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLimeTorrentsSearchAndFeed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><item>
  <title>The.Matrix.1999.1080p.BluRay.x264-GRP</title>
  <link>https://www.limetorrents.lol/The-Matrix-torrent-123.html</link>
  <pubDate>Mon, 09 Dec 2026 12:00:00 +0000</pubDate>
  <size>2147483648</size>
  <description>Seeds: 31 , Leechers 4, Size: 2.00 GB</description>
  <enclosure url="http://itorrents.org/torrent/ABCDEF0123456789ABCDEF0123456789ABCDEF01.torrent" length="2147483648" type="application/x-bittorrent" />
</item></channel></rss>`))
	}))
	defer srv.Close()

	c := siteClient(srv.URL, "limetorrents", "")
	items, err := c.Search(context.Background(), Query{Title: "The Matrix", Year: 1999})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	it := items[0]
	if it.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || it.Size != 2147483648 ||
		*it.Seeders != 31 || *it.Peers != 35 ||
		!strings.HasPrefix(it.Link, "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01") {
		t.Fatalf("unexpected item: %+v", it)
	}
	if seen[0] != "/searchrss/movies/The%20Matrix%201999/" {
		t.Fatalf("search path = %q", seen[0])
	}

	feed, err := c.Feed(context.Background(), nil)
	if err != nil || len(feed) != 1 {
		t.Fatalf("feed err=%v len=%d", err, len(feed))
	}
	if seen[1] != "/rss/" {
		t.Fatalf("feed path = %q", seen[1])
	}
}

func TestLimeTorrentsOddAnswers(t *testing.T) {
	h := "abcdef0123456789abcdef0123456789abcdef01"
	item := func(size, url string) string {
		return `<rss><channel><item><title>A</title>` + size + `<enclosure url="` + url + `" length="7"/></item></channel></rss>`
	}
	if _, err := parseLimeTorrents([]byte(`<!DOCTYPE html><html><head><title>Just a moment</title></head><body><p>x</p></body></html>`)); err == nil {
		t.Fatal("a web page must be an error, not an empty list")
	}
	items, err := parseLimeTorrents([]byte(item(`<size>1.5 GB</size>`, "http://itorrents.org/torrent/"+h+".torrent")))
	if err != nil || len(items) != 1 || items[0].Size != 3<<29 {
		t.Fatalf("text size: %+v %v", items, err)
	}
	items, err = parseLimeTorrents([]byte(`<rss><channel><item><title>A</title><size>9</size><description>Seeds: 1,234 , Leechers 2,001</description><enclosure url="x/` + h + `.torrent"/></item></channel></rss>`))
	if err != nil || len(items) != 1 || *items[0].Seeders != 1234 || *items[0].Peers != 3235 {
		t.Fatalf("seeders with commas: %+v %v", items, err)
	}
	items, err = parseLimeTorrents([]byte(item(``, "http://itorrents.org/torrent/"+h+".torrent")))
	if err != nil || len(items) != 1 || items[0].Size != 7 {
		t.Fatalf("length fallback: %+v %v", items, err)
	}
	items, err = parseLimeTorrents([]byte(item(`<size>5</size>`, "http://x/"+h+"ff.torrent")))
	if err != nil || len(items) != 0 {
		t.Fatalf("a 42-digit name is not a hash: %+v %v", items, err)
	}
	if items, err := parseLimeTorrents([]byte(`<rss><channel></channel></rss>`)); err != nil || len(items) != 0 {
		t.Fatalf("empty feed: %+v %v", items, err)
	}
	if _, err := siteClient("http://127.0.0.1:1", "limetorrents", "").Search(context.Background(), Query{}); err == nil {
		t.Fatal("an empty search must not return the newest list")
	}
}
