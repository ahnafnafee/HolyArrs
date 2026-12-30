package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A site's own key header goes with the file, and not on to another site the
// download redirects to.
func TestKeyHeaderDoesNotFollowARedirectToAnotherSite(t *testing.T) {
	var leaked string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-Api-Key")
		_, _ = w.Write(grabPayload)
	}))
	t.Cleanup(other.Close)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("X-Api-Key") != "secretkey":
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/away.torrent":
			http.Redirect(w, r, "http://cdn.example/x.torrent", http.StatusFound)
		case r.URL.Path == "/again.torrent":
			http.Redirect(w, r, "/x.torrent", http.StatusFound)
		default:
			_, _ = w.Write(grabPayload)
		}
	}))
	t.Cleanup(site.Close)
	fakeDNS(t, map[string]string{"site.example": hostPort(t, site), "cdn.example": hostPort(t, other)}, true)
	hdr := http.Header{"X-Api-Key": {"secretkey"}}
	for _, path := range []string{"/away.torrent", "/again.torrent"} {
		if b, _, err := fetchGrabLinkHeader(context.Background(), "http://site.example"+path, addFetchMax, nil, "", hdr); err != nil || string(b) != string(grabPayload) {
			t.Fatalf("%s: %q %v", path, b, err)
		}
	}
	if leaked != "" {
		t.Fatalf("the key went to another site")
	}
}
