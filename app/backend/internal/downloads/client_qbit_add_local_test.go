package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// A link typed in by hand reaches the home network only at a Source's own
// address, even when the Downloader may use the local network.
func TestManualLinkLocalNeedsSourceHost(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(tinyTorrent))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	link := srv.URL + "/a.torrent"
	f := &manageFake{answers: map[string]string{"torrents/info": `[]`, "torrents/add": "Ok."}}
	q := NewQbittorrent(f.start(t), nil)

	out, err := q.AddTorrents(context.Background(), AddBatch{Links: []string{link}, AllowLocal: true})
	if err != nil || out.Failed != 1 || out.Added != 0 || hits != 0 {
		t.Fatalf("private link with the Downloader setting alone: %+v hits=%d %v", out, hits, err)
	}
	out, err = q.AddTorrents(context.Background(), AddBatch{Links: []string{link}, AllowLocal: true,
		LocalHosts: map[string]bool{"127.0.0.1:" + u.Port(): true}})
	if err != nil || out.Added != 1 || hits != 1 {
		t.Fatalf("a Source's own address stays readable: %+v hits=%d %v", out, hits, err)
	}
}

// Other spellings of a local address, another port on the Source's host and a
// redirect away from it are all refused; a different case of the name is not.
func TestManualLinkLocalBypasses(t *testing.T) {
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(tinyTorrent))
	}))
	defer other.Close()
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL+"/a.torrent", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(tinyTorrent))
	}))
	defer own.Close()
	ou, _ := url.Parse(own.URL)
	xu, _ := url.Parse(other.URL)
	hosts := map[string]bool{"localhost:" + ou.Port(): true}
	f := &manageFake{answers: map[string]string{"torrents/info": `[]`, "torrents/add": "Ok."}}
	q := NewQbittorrent(f.start(t), nil)
	for _, bad := range []string{
		"http://127.0.0.1:" + ou.Port() + "/a.torrent",          // same machine, other spelling
		"http://[::ffff:127.0.0.1]:" + ou.Port() + "/a.torrent", // mapped IPv6
		"http://localhost:" + xu.Port() + "/a.torrent",          // other port
		"http://localhost:" + ou.Port() + "/away",               // redirect off the Source
	} {
		out, err := q.AddTorrents(context.Background(), AddBatch{Links: []string{bad}, AllowLocal: true, LocalHosts: hosts})
		if err != nil || out.Added != 0 || out.Failed != 1 {
			t.Fatalf("%s: %+v %v", bad, out, err)
		}
	}
	if hits != 0 {
		t.Fatalf("another local address was reached %d times", hits)
	}
	out, err := q.AddTorrents(context.Background(), AddBatch{Links: []string{"http://LocalHost.:" + ou.Port() + "/a.torrent"}, AllowLocal: true, LocalHosts: hosts})
	if err != nil || out.Added != 1 {
		t.Fatalf("the Source's own name in another case: %+v %v", out, err)
	}
}
