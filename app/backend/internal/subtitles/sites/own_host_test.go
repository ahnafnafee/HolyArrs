package sites

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// A subtitle site that may reach the local network reaches only its own
// address there: a download link it hands out on another host goes out over
// the public-only rule.
func TestOffSiteLinkStaysPublicForALocalSite(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("own")) }))
	t.Cleanup(site.Close)
	var conns atomic.Int32
	other := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("other")) }))
	other.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	other.StartTLS()
	t.Cleanup(other.Close)
	c, err := newClient(Config{URL: site.URL, AllowLocal: true, GapMS: 1})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := c.fetch(context.Background(), site.URL+"/own", 64); err != nil || string(b) != "own" {
		t.Fatalf("the site's own address: %q %v", b, err)
	}
	link := "https://localhost:" + other.URL[strings.LastIndex(other.URL, ":")+1:] + "/x.srt"
	_, _ = c.fetch(context.Background(), link, 64)
	if conns.Load() != 0 {
		t.Fatal("an off-site link reached another local address")
	}
}
