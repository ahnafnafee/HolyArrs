package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestOutsideRedirectBlocksCrossHostAndSchemeChange(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var evilHits atomic.Int32
	var leakedToken atomic.Value
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits.Add(1)
		if tok := r.Header.Get("X-Plex-Token"); tok != "" {
			leakedToken.Store(tok)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer evil.Close()

	var sameHostToken atomic.Value
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cross":
			http.Redirect(w, r, evil.URL+"/steal", http.StatusFound)
		case "/same":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			sameHostToken.Store(r.Header.Get("X-Plex-Token"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"user":"ok"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer origin.Close()

	a := New(s, Options{HTTP: origin.Client()})
	defer a.Close()

	ctx := context.Background()

	// Cross-host redirect must stop before reaching evil.
	var out map[string]any
	status, err := a.fetch(ctx, http.MethodGet, origin.URL+"/cross", map[string]string{"X-Plex-Token": "PLEX_TOKEN"}, nil, &out)
	if err != nil {
		t.Fatalf("cross-host fetch err: %v", err)
	}
	if status != http.StatusFound {
		t.Fatalf("cross-host status = %d, want 302", status)
	}
	if evilHits.Load() != 0 {
		t.Fatalf("evil server received %d requests (leaked=%v)", evilHits.Load(), leakedToken.Load())
	}

	// Scheme downgrade on the same host must also stop.
	httpsURL, _ := url.Parse("https://plex.tv/api/v2/user")
	httpURL, _ := url.Parse("http://plex.tv/api/v2/user")
	if err := a.http.CheckRedirect(&http.Request{URL: httpURL}, []*http.Request{{URL: httpsURL}}); err != http.ErrUseLastResponse {
		t.Fatalf("scheme downgrade err = %v, want http.ErrUseLastResponse", err)
	}

	// Same-host, same-scheme redirect succeeds and keeps the header.
	out = nil
	status, err = a.fetch(ctx, http.MethodGet, origin.URL+"/same", map[string]string{"X-Plex-Token": "PLEX_TOKEN"}, nil, &out)
	if err != nil {
		t.Fatalf("same-host fetch err: %v", err)
	}
	if status != http.StatusOK || out["user"] != "ok" {
		t.Fatalf("same-host status=%d out=%v", status, out)
	}
	if got, _ := sameHostToken.Load().(string); got != "PLEX_TOKEN" {
		t.Fatalf("same-host token = %q, want PLEX_TOKEN", got)
	}
}
