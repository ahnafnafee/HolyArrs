package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestBuiltInDirectURLBoundary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid intake reached the engine")
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	client := NewBuiltInDirect(srv.URL, "", srv.Client())
	for _, address := range []string{"", "file:///client.png", "magnet:?dn=a", "ftp://example.invalid", "https:folder", "http://", "//example.invalid/file"} {
		if _, err := client.Add(context.Background(), AddRequest{URL: address}); err == nil {
			t.Fatal("invalid direct intake accepted")
		}
	}
}

func TestBuiltInAdapterProtocols(t *testing.T) {
	for _, tc := range []struct{ adapter, protocol string }{
		{"holyarrs-torrent", "torrent"},
		{"holyarrs-usenet", "usenet"},
		{"holyarrs-soulseek", "soulseek"},
		{"holyarrs-direct", "direct"},
	} {
		var d domain.Downloader
		if err := fill(Input{Name: "Built-in", Adapter: tc.adapter, URL: "http://127.0.0.1:1"}, &d, true); err != nil {
			t.Fatalf("%s: %v", tc.adapter, err)
		}
		if d.Adapter != tc.adapter || d.Protocol != tc.protocol {
			t.Fatalf("%s: adapter=%q protocol=%q want %q", tc.adapter, d.Adapter, d.Protocol, tc.protocol)
		}
		if !isBuiltInAdapter(tc.adapter) {
			t.Fatalf("%s not recognised as Built-in", tc.adapter)
		}
	}
	var d domain.Downloader
	if err := fill(Input{Name: "Unknown", Adapter: "unknown-kind", URL: "http://127.0.0.1:1"}, &d, true); !errors.Is(err, ErrAdapter) {
		t.Fatalf("unknown adapter error = %v", err)
	}
}

func TestBuiltInEngineForRegistersAllFourProtocols(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		adapter string
		check   func(Engine) bool
	}{
		{"holyarrs-torrent", func(e Engine) bool { _, ok := e.(*Qbittorrent); return ok }},
		{"holyarrs-usenet", func(e Engine) bool { _, ok := e.(*Sabnzbd); return ok }},
		{"holyarrs-soulseek", func(e Engine) bool {
			s, ok := e.(*BuiltInSoulseek)
			return ok && s.Category == "music"
		}},
		{"holyarrs-direct", func(e Engine) bool {
			a, ok := e.(*BuiltInDirect)
			return ok && a.Category == "direct"
		}},
	} {
		m := &Manager{}
		d := domain.Downloader{Adapter: tc.adapter, URL: "http://127.0.0.1:1", AllowLocal: true, Category: "direct"}
		if tc.adapter == "holyarrs-soulseek" {
			d.Category = "music"
		}
		e, err := m.EngineFor(ctx, d)
		if err != nil {
			t.Fatalf("%s: %v", tc.adapter, err)
		}
		if !tc.check(e) {
			t.Fatalf("%s returned %T", tc.adapter, e)
		}
	}
}

func TestBuiltInSoulseekClient(t *testing.T) {
	deleteSeen := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Engine-Token") != "engine-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v0/application":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version": map[string]any{"current": "0.26.2.0"},
				"server":  map[string]any{"isConnected": false},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v0/transfers/downloads":
			_ = json.NewEncoder(w).Encode([]any{map[string]any{
				"username": "alice",
				"directories": []any{map[string]any{
					"directory": "/music/artist",
					"files": []any{map[string]any{
						"id": "xfer-1", "username": "alice", "filename": "/music/artist/song.flac",
						"state": "InProgress", "size": 1000, "bytesTransferred": 250,
						"percentComplete": 25.0, "averageSpeed": 50, "requestedAt": "2026-12-18T01:02:03Z",
					}},
				}},
			}})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v0/transfers/downloads/alice/xfer-1":
			deleteSeen = r.URL.Query().Get("remove") == "true"
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := NewBuiltInSoulseek(srv.URL, "engine-token", srv.Client())
	c.Category = "music"
	health, err := c.Health(ctx)
	if err != nil || health.Version != "0.26.2.0" || !strings.Contains(health.Note, "not connected") {
		t.Fatalf("Health = %+v, %v", health, err)
	}
	jobs, err := c.List(ctx, "music")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("List = %+v, %v", jobs, err)
	}
	job := jobs[0]
	if job.ID != "xfer-1" || job.Name != "song.flac" || job.State != StateDownloading || job.Progress != 0.25 || job.Size != 1000 {
		t.Fatalf("job = %+v", job)
	}
	got, err := c.Get(ctx, "xfer-1")
	if err != nil || got.ID != "xfer-1" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := c.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Get error = %v", err)
	}
	if _, err := c.Add(ctx, AddRequest{Name: "song"}); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("Add error = %v, want ErrNotSupported", err)
	}
	if err := c.Remove(ctx, "xfer-1", true); !errors.Is(err, ErrNotSupported) || deleteSeen {
		t.Fatal("unsupported file removal must keep the transfer")
	}
	if err := c.Remove(ctx, "xfer-1", false); err != nil || !deleteSeen {
		t.Fatalf("Remove = %v, deleteSeen=%v", err, deleteSeen)
	}
	if err := c.Remove(ctx, "missing", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Remove error = %v", err)
	}
	if caps := c.Capabilities(); len(caps) == 0 {
		t.Fatal("Capabilities empty")
	}
	bad := NewBuiltInSoulseek(srv.URL, "wrong-token", srv.Client())
	if _, err := bad.Health(ctx); !errors.Is(err, ErrAuth) {
		t.Fatalf("wrong token Health error = %v, want ErrAuth", err)
	}
}
