package metadata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fallbackRig is a metadata server that can be down (Cloudflare's 530) and
// a TMDB stand-in that takes only the owner's own key.
type fallbackRig struct {
	down             atomic.Bool
	server, tmdb     atomic.Int32
	serverURL, tmdbU string
	tmdbAuth         atomic.Value // string
}

func newFallbackRig(t *testing.T) *fallbackRig {
	t.Helper()
	g := &fallbackRig{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.server.Add(1)
		if g.down.Load() {
			w.WriteHeader(530)
			return
		}
		if !strings.HasPrefix(r.URL.Path, TMDBPath) || r.Header.Get("Authorization") != "Bearer install-cred" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"id":5,"title":"From the server"}`))
	}))
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.tmdb.Add(1)
		g.tmdbAuth.Store(r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "Bearer own-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"id":5,"title":"From TMDB"}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(direct.Close)
	g.serverURL, g.tmdbU = srv.URL, direct.URL
	return g
}

// client is a TMDB client through the server, falling back with key.
func (g *fallbackRig) client(key string, hold time.Duration) (*TMDB, *Fallback) {
	f := &Fallback{Key: func(context.Context) (string, error) { return key, nil }, Base: g.tmdbU, Hold: hold}
	install := func(context.Context) (string, error) { return "install-cred", nil }
	route := func(context.Context) TMDBRoute {
		return TMDBRoute{Base: g.serverURL + TMDBPath, Access: install, Fallback: f}
	}
	return &TMDB{Route: route, Gap: time.Millisecond}, f
}

func (g *fallbackRig) movie(t *testing.T, p *TMDB) (string, error) {
	t.Helper()
	m, err := p.Movie(NoCache(context.Background()), "tmdb:5")
	return m.Name, err
}

// While the server is down, reads go to TMDB with the saved key, and the
// server is not asked again until the hold ends.
func TestFallbackUsesOwnKeyWhileServerDown(t *testing.T) {
	g := newFallbackRig(t)
	g.down.Store(true)
	p, f := g.client("own-token", time.Hour)
	for i := 0; i < 2; i++ {
		if name, err := g.movie(t, p); err != nil || name != "From TMDB" {
			t.Fatalf("read %d: %q %v", i, name, err)
		}
	}
	if g.server.Load() != 1 || g.tmdb.Load() != 2 || !f.Using() {
		t.Fatalf("server asked %d times, TMDB %d, using %v", g.server.Load(), g.tmdb.Load(), f.Using())
	}
	if auth, _ := g.tmdbAuth.Load().(string); auth != "Bearer own-token" {
		t.Fatalf("TMDB got %q, want the own key and never the install's", auth)
	}
}

// Once the hold ends the server is asked again, and an answer switches
// reads back to it.
func TestFallbackBackWhenServerAnswers(t *testing.T) {
	g := newFallbackRig(t)
	g.down.Store(true)
	p, f := g.client("own-token", time.Nanosecond)
	if name, err := g.movie(t, p); err != nil || name != "From TMDB" {
		t.Fatalf("while down: %q %v", name, err)
	}
	g.down.Store(false)
	time.Sleep(time.Millisecond)
	if name, err := g.movie(t, p); err != nil || name != "From the server" {
		t.Fatalf("after recovery: %q %v", name, err)
	}
	if f.Using() || f.down() || g.tmdb.Load() != 1 {
		t.Fatalf("still on TMDB: using %v, down %v, TMDB asked %d", f.Using(), f.down(), g.tmdb.Load())
	}
}

// With no key saved, or a key TMDB refuses, the server's error stands.
func TestFallbackKeepsServerErrorWithoutKey(t *testing.T) {
	for key, asked := range map[string]int32{"": 0, "wrong-token": 1} {
		g := newFallbackRig(t)
		g.down.Store(true)
		p, _ := g.client(key, time.Hour)
		_, err := g.movie(t, p)
		if !errors.Is(err, ErrServiceUnavailable) || errors.Is(err, ErrNoAccess) || g.tmdb.Load() != asked {
			t.Fatalf("key %q: %v, TMDB asked %d times; want the server's down error", key, err, g.tmdb.Load())
		}
	}
}

// Being asked to wait, or a refused install, is the server answering: no
// fallback for those.
func TestFallbackOnlyWhenDown(t *testing.T) {
	ctx := context.Background()
	for _, err := range []error{ErrRateLimited, ErrServiceBusy, ErrNoAccess, ErrNotFound} {
		if serverDown(ctx, err) {
			t.Errorf("%v counts as down", err)
		}
	}
	for _, err := range []error{ErrServiceUnavailable, ErrServiceSlow} {
		if !serverDown(ctx, err) {
			t.Errorf("%v does not count as down", err)
		}
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if serverDown(done, ErrServiceUnavailable) {
		t.Error("a caller that gave up counts as down")
	}
}

// A saved TMDB key adds TMDB itself to the server mode's addresses.
func TestFallbackHost(t *testing.T) {
	saved := func(k string) bool { return k == KeyTMDB }
	none := func(string) bool { return false }
	if !slices.Contains(ModeHosts(ModeServer, saved), "api.themoviedb.org") || slices.Contains(ModeHosts(ModeServer, none), "api.themoviedb.org") {
		t.Fatal("api.themoviedb.org should be listed exactly when a TMDB key is saved")
	}
}
