package discover

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// downDiscover is a discover surface whose details lookup fails.
type downDiscover struct {
	*metadata.Static
	err error
}

func (d downDiscover) Discover(context.Context, string, string, string, string) ([]metadata.DiscoverItem, error) {
	return nil, d.err
}

func (d downDiscover) Details(context.Context, string, string) (metadata.Details, error) {
	return metadata.Details{}, d.err
}

func detailsRig(t *testing.T, err error, calls *atomic.Int32) (*httptest.Server, *Handlers, *database.Store) {
	t.Helper()
	s, e := database.Open(t.TempDir(), database.Options{})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	if e := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, e := tx.Exec(`INSERT INTO titles(id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, overview, backdrop, source_ids, metadata_source, state, why_added)
			VALUES (1, '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'movie', 'Dune', 'Dune', 2021, 'Stored overview.', '/api/v1/artwork/b.jpg', '{"tmdb":"438631","imdb":"tt1160419"}', 'tmdb', 'active', 'by_hand')`)
		if e != nil {
			return e
		}
		_, e = tx.Exec(`INSERT INTO titles(id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, metadata_source, state, why_added)
			VALUES (2, '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'show', 'Severance', 'Severance', 2022, '{"tmdb":"95396","tvdb":"371980"}', 'tmdb', 'active', 'by_hand')`)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	h := testHandlers(s, downDiscover{&metadata.Static{}, err})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	h.FillCardArt = func(*http.Request, []ItemView) {}
	h.QueueCardItems = func(context.Context, []engine.Item) {}
	h.PluginDetails = func(_ context.Context, kind string, ids map[string]string) (metadata.DetailsFallback, bool) {
		calls.Add(1)
		return metadata.DetailsFallback{IDs: ids, Overview: "From my server.", Tagline: "Fear is the mind-killer.", People: []metadata.DetailPerson{{Name: "Ana Reyes", Role: "actor"}}}, true
	}
	m := http.NewServeMux()
	h.Routes(m)
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return srv, h, s
}

func TestPluginDetailsFillsInWhenLookupFailed(t *testing.T) {
	var calls atomic.Int32
	srv, _, s := detailsRig(t, metadata.ErrServiceUnavailable, &calls)
	body := string(do(t, "GET", srv.URL+"/api/v1/metadata/movie/438631", "", 200))
	for _, want := range []string{`"name":"Dune"`, `"year":2021`, `"overview":"Stored overview."`, `"backdrop":"/api/v1/artwork/b.jpg"`, "Fear is the mind-killer.", "Ana Reyes", `"partial":true`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s: %s", want, body)
		}
	}
	if strings.Contains(body, "From my server.") {
		t.Error("the stored overview must win over the plugin's")
	}
	if _, ok := metadata.LoadKept[metadata.Details](context.Background(), s, "details|movie|438631"); ok {
		t.Error("a plugin answer must not be saved as the title's copy")
	}
	var name string
	var year int
	if err := s.Read().QueryRow("SELECT name, year FROM titles WHERE id = 1").Scan(&name, &year); err != nil || name != "Dune" || year != 2021 {
		t.Errorf("name and year are never written: %q %d %v", name, year, err)
	}
}

func TestPluginDetailsForAShowWithNoStoredText(t *testing.T) {
	var calls atomic.Int32
	srv, h, _ := detailsRig(t, metadata.ErrServiceUnavailable, &calls)
	var asked map[string]string
	h.PluginDetails = func(_ context.Context, kind string, ids map[string]string) (metadata.DetailsFallback, bool) {
		asked = ids
		return metadata.DetailsFallback{IDs: ids, Overview: "Office workers split their memories."}, kind == "show"
	}
	body := string(do(t, "GET", srv.URL+"/api/v1/metadata/show/95396", "", 200))
	if asked["tvdb"] != "371980" || !strings.Contains(body, "Office workers") || !strings.Contains(body, `"name":"Severance"`) {
		t.Fatalf("asked %v, page %s", asked, body)
	}
}

func TestPluginDetailsStaysOutWhenNotNeeded(t *testing.T) {
	t.Run("title not in the library", func(t *testing.T) {
		var calls atomic.Int32
		srv, _, _ := detailsRig(t, metadata.ErrServiceUnavailable, &calls)
		do(t, "GET", srv.URL+"/api/v1/metadata/movie/999", "", 503)
		if calls.Load() != 0 {
			t.Error("the plugin was asked about a title the library does not hold")
		}
	})
	t.Run("a saved copy exists", func(t *testing.T) {
		var calls atomic.Int32
		srv, h, _ := detailsRig(t, metadata.ErrServiceUnavailable, &calls)
		saved := metadata.Details{DiscoverItem: metadata.DiscoverItem{TMDBID: "438631", Kind: "movie", Name: "Dune", Overview: "From TMDB."}}
		h.Cache.Put("details|movie|438631", Entry{At: time.Now(), Details: &saved})
		body := string(do(t, "GET", srv.URL+"/api/v1/metadata/movie/438631", "", 200))
		if !strings.Contains(body, "From TMDB.") || calls.Load() != 0 {
			t.Errorf("saved copy wins, plugin asked %d times: %s", calls.Load(), body)
		}
	})
	t.Run("lookup works", func(t *testing.T) {
		var calls atomic.Int32
		srv, h, _ := detailsRig(t, nil, &calls)
		_ = h
		do(t, "GET", srv.URL+"/api/v1/metadata/movie/438631", "", 200)
		if calls.Load() != 0 {
			t.Error("the plugin was asked although the metadata lookup answered")
		}
	})
	t.Run("plugin gives nothing", func(t *testing.T) {
		var calls atomic.Int32
		srv, h, _ := detailsRig(t, metadata.ErrServiceUnavailable, &calls)
		h.PluginDetails = func(context.Context, string, map[string]string) (metadata.DetailsFallback, bool) {
			return metadata.DetailsFallback{}, false
		}
		do(t, "GET", srv.URL+"/api/v1/metadata/movie/438631", "", 503)
	})
}
