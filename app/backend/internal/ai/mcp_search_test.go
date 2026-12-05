package ai

import (
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const downLine = "Metadata server is down, searches and new artwork will return when it's back"

// searchRig answers the plain-words search with titles, and the outside
// lookups with a movie and a show, or the server's down error when down.
func searchRig(t *testing.T, titles []any, down bool) *rig {
	g := newRig(t)
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/search":
			q := map[string]any{"text": r.URL.Query().Get("q"), "plain": true}
			webserver.WriteJSON(w, http.StatusOK, map[string]any{"query": q, "titles": titles, "more": []any{}})
		case "/api/v1/titles/lookup", "/api/v1/shows/lookup":
			if down {
				webserver.Fail(w, http.StatusServiceUnavailable, downLine)
				return
			}
			key := map[string]string{"/api/v1/titles/lookup": "movies", "/api/v1/shows/lookup": "shows"}[r.URL.Path]
			webserver.WriteJSON(w, http.StatusOK, map[string]any{key: []any{map[string]any{"name": "The Getaway", "year": 1972}}})
		case "/api/v1/health/states":
			webserver.WriteJSON(w, http.StatusOK, map[string]any{"states": []any{}})
		case "/api/v1/metadata/health":
			webserver.WriteJSON(w, http.StatusOK, map[string]any{"up": !down})
		}
	})
	return g
}

// A plain name is looked up outside the Library too, as movies and shows.
func TestSearchTitlesLooksOutside(t *testing.T) {
	g := searchRig(t, []any{}, false)
	m, text, isErr := g.tool("search_titles", map[string]any{"query": "The Getaway 1972"})
	if isErr || m["more_movies"] == nil || m["more_shows"] == nil || m["metadata_unavailable"] != nil {
		t.Fatalf("search: %v %q", m, text)
	}
}

// With the metadata server down the search is an error that says so, not
// an empty answer; Library titles that matched still come back, flagged.
func TestSearchTitlesSaysServerDown(t *testing.T) {
	g := searchRig(t, []any{}, true)
	_, text, isErr := g.tool("search_titles", map[string]any{"query": "The Getaway 1972"})
	if !isErr || !strings.Contains(text, "Metadata server is down") {
		t.Fatalf("down, nothing in the Library: %v %q", isErr, text)
	}
	g = searchRig(t, []any{map[string]any{"name": "The Getaway", "year": 1972}}, true)
	m, text, isErr := g.tool("search_titles", map[string]any{"query": "The Getaway"})
	if isErr || m["metadata_unavailable"] != true || m["note"] != downLine || len(m["titles"].([]any)) != 1 {
		t.Fatalf("down, in the Library: %v %q", m, text)
	}
}

// The health tool names the metadata server's state.
func TestHealthToolHasMetadataServer(t *testing.T) {
	g := searchRig(t, nil, true)
	m, text, isErr := g.tool("health", map[string]any{})
	ms, _ := m["metadata_server"].(map[string]any)
	if isErr || ms["up"] != false || m["states"] == nil {
		t.Fatalf("health: %v %q", m, text)
	}
}

// One lookup failing while the other finds titles still answers, flagged.
func TestSearchTitlesPartlyDown(t *testing.T) {
	g := searchRig(t, []any{}, false)
	inner := g.h.Inner
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/shows/lookup" {
			webserver.Fail(w, http.StatusServiceUnavailable, downLine)
			return
		}
		inner.ServeHTTP(w, r)
	})
	m, text, isErr := g.tool("search_titles", map[string]any{"query": "The Getaway"})
	if isErr || m["more_movies"] == nil || m["metadata_unavailable"] != true || m["note"] != downLine {
		t.Fatalf("shows down: %v %q", m, text)
	}
}
