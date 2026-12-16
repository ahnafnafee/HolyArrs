package sources

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A Source may answer with a link that names no server (RundfunkArr does, #2164):
// it is read from the Source's own address, as Sonarr does, and never carries the key.
func TestRelativeReleaseLinkComesFromTheSource(t *testing.T) {
	cases := []struct{ sent, want string }{
		{"/api/newznab/nzb?u=a%2Fb&amp;x=1", "HOST/api/newznab/nzb?u=a%2Fb&x=1"},
		{"nzb?id=2", "HOST/sub/nzb?id=2"},
		{" /trimmed ", "HOST/trimmed"},
		{"?id=3", "HOST/sub/api?id=3"},
		{"//other.example/f.nzb", "http://other.example/f.nzb"},
		{"https://other.example/a b?x=%2F", "https://other.example/a b?x=%2F"},
		{" https://other.example/spaced ", "https://other.example/spaced"},
		{"magnet:?xt=urn:btih:abc", "magnet:?xt=urn:btih:abc"},
	}
	feed := `<rss><channel>`
	for _, c := range cases {
		feed += `<item><title>t</title><enclosure url="` + c.sent + `" type="application/x-nzb"/></item>`
	}
	feed += `<item><title>t</title><enclosure url=" "/><link>/from-link</link></item>` +
		`<item><title>no link at all</title><enclosure url=" "/><link> </link></item></channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/></searching></caps>`))
			return
		}
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	check := func(name string, got []Item, err error) {
		t.Helper()
		if err != nil || len(got) != len(cases)+1 {
			t.Fatalf("%s: %d items, %v", name, len(got), err)
		}
		want := append(cases[:len(cases):len(cases)], struct{ sent, want string }{"/from-link", "HOST/from-link"})
		for n, c := range want {
			w := c.want
			if len(w) > 4 && w[:4] == "HOST" {
				w = srv.URL + w[4:]
			}
			if got[n].Link != w {
				t.Errorf("%s: %q gave %q, want %q", name, c.sent, got[n].Link, w)
			}
		}
	}
	allow := func(net.IP) bool { return true }
	for _, format := range []string{"newznab", "rss"} {
		c := New(Config{URL: srv.URL + "/sub/api", Format: format, APIKey: "k9", AllowAddr: allow})
		got, err := c.Feed(context.Background(), nil)
		check(format+" feed", got, err)
		if format == "newznab" {
			got, err = c.Search(context.Background(), Query{Title: "t"})
			check(format+" search", got, err)
		}
	}
}

// A plugin's Source may do the same; the link stays on that plugin, the only way its file is fetched.
func TestRelativeReleaseLinkStaysOnThePlugin(t *testing.T) {
	c := New(Config{URL: "plugin://books", Format: "newznab"})
	got, err := c.items([]byte(`<rss><channel><item><title>t</title><link>/get?id=1</link></item></channel></rss>`))
	if err != nil || len(got) != 1 || got[0].Link != "plugin://books/get?id=1" {
		t.Fatalf("%+v, %v", got, err)
	}
}

// A key in the Source's path comes along with the address, and is hidden before the link is stored.
func TestRelativeReleaseLinkHidesAPathKey(t *testing.T) {
	c := New(Config{URL: "http://h/k9k9k9/api", Format: "newznab", PathKeys: []string{"k9k9k9"}})
	got, err := c.items([]byte(`<rss><channel><item><title>t</title><link>nzb?id=1</link></item></channel></rss>`))
	if err != nil || len(got) != 1 || got[0].Link != "http://h/k9k9k9/nzb?id=1" {
		t.Fatalf("%+v, %v", got, err)
	}
	if kept := cleanLink(got[0].Link, []string{"k9k9k9"}); strings.Contains(kept, "k9k9k9") {
		t.Fatalf("stored %q", kept)
	}
}

// A short link stored by an older version is completed when it is grabbed; a built-in site's is its own business.
func TestFullLink(t *testing.T) {
	for _, c := range []struct{ source, format, link, want string }{
		{"http://h:6767/api/newznab", "newznab", "/api/newznab/nzb?u=1", "http://h:6767/api/newznab/nzb?u=1"},
		{"http://h:9696/5/", "torznab", "dl?id=1", "http://h:9696/5/dl?id=1"},
		{"http://h", "newznab", "https://other/f.nzb", "https://other/f.nzb"},
		{"http://h", "site", "/torrent/1", "/torrent/1"},
		{"http://h", "newznab", "", ""},
		{"http://h", "newznab", "/a%zz", "/a%zz"},
	} {
		if got := fullLink(c.source, c.format, c.link); got != c.want {
			t.Errorf("%s + %q = %q, want %q", c.source, c.link, got, c.want)
		}
	}
}
