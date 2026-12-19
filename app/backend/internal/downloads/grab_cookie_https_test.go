package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A site read over https keeps its sign-in cookie off plain http, whether the
// file link itself is http or the site redirects to one.
func TestCookieStaysOffPlainHTTP(t *testing.T) {
	hdr := http.Header{"Cookie": {"uid=1; pass=secret"}}
	for link, want := range map[string]bool{
		"https://site.example/x.torrent":      true,
		"https://site.example:8443/x.torrent": true,
		"http://site.example/x.torrent":       false,
		"HTTP://SITE.example/x.torrent":       false,
	} {
		if got := sourceHeaderFor("https://site.example", link, hdr) != nil; got != want {
			t.Errorf("%s: cookie sent %v, want %v", link, got, want)
		}
	}
	if sourceHeaderFor("http://site.example", "http://site.example/x.torrent", hdr) == nil {
		t.Error("a site that is itself on http lost its cookie")
	}

	var plain []string
	rt := rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.URL.Scheme == "https" {
			if r.Header.Get("Cookie") == "" {
				t.Error("the https call has no cookie")
			}
			w.Header().Set("Location", "http://site.example/y.torrent")
			w.WriteHeader(http.StatusFound)
		} else {
			plain = append(plain, r.Header.Get("Cookie"))
			w.WriteString("file")
		}
		res := w.Result()
		res.Request = r
		return res, nil
	})
	if _, _, err := fetchGrabLinkHeader(context.Background(), "https://site.example/x.torrent", addFetchMax, rt, "", hdr); err != nil {
		t.Fatal(err)
	}
	if strings.Join(plain, "") != "" || len(plain) != 1 {
		t.Fatalf("plain http calls carried %q", plain)
	}
}
