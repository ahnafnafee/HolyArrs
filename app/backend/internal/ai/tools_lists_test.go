package ai

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// listRig answers the routes the list tools read.
func listRig(t *testing.T) *rig {
	g := newRig(t)
	slot := func(state string) []any { return []any{map[string]any{"state": state}} }
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v any
		switch r.URL.Path {
		case "/api/v1/titles":
			ts := []any{
				map[string]any{"id": 1, "kind": "artist", "name": "Band", "artist": map[string]any{"albums": 3, "tracks": 30, "in_library": 12}},
				map[string]any{"id": 2, "kind": "artist", "name": "Nothing Yet", "artist": map[string]any{"albums": 1, "tracks": 9, "in_library": 0}},
				map[string]any{"id": 3, "kind": "show", "name": "Show", "year": 2015, "show": map[string]any{"episodes": 8, "in_library": 8}},
				map[string]any{"id": 4, "kind": "movie", "name": "Wanted", "slots": slot("wanted")},
				map[string]any{"id": 5, "kind": "movie", "name": "Upgrading", "slots": []any{map[string]any{"state": "downloading", "file": map[string]any{"ID": 9}}}},
			}
			for i := range 450 {
				ts = append(ts, map[string]any{"id": 100 + i, "kind": "movie", "name": fmt.Sprint("Movie ", i), "slots": slot("in_library")})
			}
			v = map[string]any{"titles": ts}
		case "/api/v1/titles/1/albums":
			v = map[string]any{"albums": []any{map[string]any{"id": 11, "name": "First", "tracks": 12, "in_library": 12}, map[string]any{"id": 12, "name": "Second", "tracks": 9, "in_library": 0}}}
		case "/api/v1/albums/11/tracks":
			v = map[string]any{"tracks": []any{map[string]any{"disc": 1, "number": 1, "name": "Intro", "slots": slot("in_library")}, map[string]any{"disc": 1, "number": 2, "name": "Lost", "slots": slot("wanted")}}}
		case "/api/v1/titles/3/episodes":
			v = map[string]any{"episodes": []any{map[string]any{"season": 1, "episode": 2, "name": r.URL.Query().Get("season"), "slots": slot("better_wanted")}}}
		default:
			webserver.Fail(w, http.StatusNotFound, "not found")
			return
		}
		webserver.WriteJSON(w, http.StatusOK, v)
	})
	return g
}

func TestListTools(t *testing.T) {
	g := listRig(t)
	list := func(tool string, args map[string]any) (map[string]any, []any) {
		t.Helper()
		m, text, isErr := g.tool(tool, args)
		if isErr {
			t.Fatalf("%s %v: %s", tool, args, text)
		}
		return m, m["items"].([]any)
	}
	first := func(items []any) map[string]any { return items[0].(map[string]any) }

	if _, got := list("list_library", map[string]any{"kind": "music"}); len(got) != 1 || first(got)["name"] != "Band" || first(got)["albums"] == nil {
		t.Errorf("artists %v", got)
	}
	if _, got := list("list_library", map[string]any{"kind": "music", "missing": true}); len(got) != 2 || got[1].(map[string]any)["have"] != false {
		t.Errorf("artists with missing %v", got)
	}
	m, got := list("list_library", map[string]any{"kind": "movie"})
	if len(got) != listPage || first(got)["name"] != "Upgrading" || fmt.Sprint(m["total"], m["pages"]) != "451 3" {
		t.Errorf("movies: %d items, total %v, pages %v, first %v", len(got), m["total"], m["pages"], first(got))
	}
	if _, got := list("list_library", map[string]any{"kind": "movie", "page": 3.0}); len(got) != 51 {
		t.Errorf("last page has %d movies", len(got))
	}
	if _, got := list("list_library", map[string]any{"kind": "movie", "page": 1e12}); len(got) != 51 {
		t.Errorf("a huge page should give the last page, got %d movies", len(got))
	}
	if _, got := list("list_albums", map[string]any{"artist_id": 1.0}); len(got) != 1 || first(got)["name"] != "First" {
		t.Errorf("albums %v", got)
	}
	if _, got := list("list_tracks", map[string]any{"album_id": 11.0}); len(got) != 1 || first(got)["name"] != "Intro" {
		t.Errorf("tracks %v", got)
	}
	if _, got := list("list_episodes", map[string]any{"show_id": 3.0, "season": 0.0}); len(got) != 1 || first(got)["name"] != "0" {
		t.Errorf("episodes %v", got)
	}
	if _, _, isErr := g.tool("list_albums", map[string]any{"artist_id": 99.0}); !isErr {
		t.Error("an unknown artist should be an error")
	}
	g.partsOff[parts.Music] = true
	if names := g.toolNames(); has(names, "list_albums") || has(names, "list_tracks") || !has(names, "list_episodes") {
		t.Errorf("tools with Music off: %v", names)
	}
}

// A slot whose file is gone from disk does not count as having it.
func TestHasFileLeavesOutGoneFiles(t *testing.T) {
	row := func(slots ...any) map[string]any { return map[string]any{"slots": slots} }
	there := map[string]any{"state": "in_library", "file_id": 1.0}
	goneEpisode := map[string]any{"state": "in_library", "file_id": 2.0, "file_missing": true}
	goneMovie := map[string]any{"state": "in_library", "file": map[string]any{"State": "missing"}}
	for name, c := range map[string]struct {
		row  map[string]any
		want bool
	}{"there": {row(there), true}, "gone episode": {row(goneEpisode), false}, "gone movie": {row(goneMovie), false}, "one of two gone": {row(goneEpisode, there), true}} {
		if got := hasFile(c.row); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
