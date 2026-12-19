package library

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TestPictureSourcesTVMaze: TVmaze posters come through on the exact
// https host only.
func TestPictureSourcesTVMaze(t *testing.T) {
	c := &ArtworkCache{Allowed: PictureSources("https://api.example.test")}
	for _, u := range []string{
		"https://static.tvmaze.com/uploads/images/original_untouched/1/4600.jpg",
		"https://image.tmdb.org/t/p/w342/x.jpg",
		"https://api.example.test/metadata/v1/img/tmdb/w342/x.jpg",
		"https://api.example.test/metadata/v1/img/tmdb/w342/x.jpg",
		"https://artworks.thetvdb.com/banners/posters/76479-3.jpg",
	} {
		if !c.allowed(u) {
			t.Errorf("refused %s", u)
		}
	}
	for _, u := range []string{
		"http://static.tvmaze.com/uploads/a.jpg",
		"https://static.tvmaze.com.evil.test/a.jpg",
		"https://static.tvmaze.com@evil.test/a.jpg",
		"https://evilstatic.tvmaze.com/a.jpg",
		"https://static.tvmaze.com:8443/a.jpg",
		"https://static.tvmaze.com/../a.jpg",
		"http://artworks.thetvdb.com/banners/a.jpg",
		"https://artworks.thetvdb.com.evil.test/a.jpg",
	} {
		if c.allowed(u) {
			t.Errorf("allowed %s", u)
		}
	}
}

// TestRehomeOldPictureStore: on the official server a picture saved with
// another host's /metadata/v1/img/ store is asked from the official one; a
// self-hosted server keeps addresses as they are.
func TestRehomeOldPictureStore(t *testing.T) {
	own := metadata.DefaultServiceURL
	c := &ArtworkCache{Allowed: PictureSources(own), Server: own}
	old := "https://old.example/metadata/v1/img/person/287/500.webp?v=2"
	if got := c.rehome(old); got != own+"/metadata/v1/img/person/287/500.webp?v=2" {
		t.Fatalf("rehome = %s", got)
	}
	if !c.allowed(old) {
		t.Fatal("old picture store refused")
	}
	for _, u := range []string{"http://old.example/metadata/v1/img/a.png", "https://old.example/metadata/v1/other/a.png", "https://u@old.example/metadata/v1/img/a.png", "https://old.example/metadata/v1/img/../a.png"} {
		if c.allowed(u) {
			t.Errorf("allowed %s", u)
		}
	}
	if c.allowedAt(old) {
		t.Fatal("a redirect to the old host itself must stay refused")
	}
	self := &ArtworkCache{Allowed: PictureSources("https://my.server"), Server: "https://my.server"}
	if self.rehome(old) != old || self.allowed(old) {
		t.Fatal("self-hosted server took another host's pictures")
	}
}

// TestRehomeFetchesFromOwnServer: the download goes to the official
// server, while the cache name stays on the saved address.
func TestRehomeFetchesFromOwnServer(t *testing.T) {
	var asked string
	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(strings.NewReader("png")), Request: r}, nil
	})
	own := metadata.DefaultServiceURL
	c := &ArtworkCache{Dir: t.TempDir(), Allowed: PictureSources(own), Server: own, HTTP: &http.Client{Transport: tr}}
	old := "https://old.example/metadata/v1/img/logo/603/500.png"
	name, err := c.Fetch(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	if asked != own+"/metadata/v1/img/logo/603/500.png" || name != ArtworkName(old) {
		t.Fatalf("asked %s, name %s", asked, name)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
