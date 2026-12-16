package ai

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// folderRig answers the Library folders route with two show folders, a
// movie folder and a look-only one.
func folderRig(t *testing.T) *rig {
	g := newRig(t)
	inner := g.h.Inner
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/library-folders" {
			webserver.WriteJSON(w, http.StatusOK, map[string]any{"library_folders": []any{
				map[string]any{"id": 1, "kind": "movie", "path": "/data/movies", "label": "", "free_space": 5},
				map[string]any{"id": 2, "kind": "show", "path": "/data/series", "label": "TV Shows"},
				map[string]any{"id": 3, "kind": "show", "path": "/data/anime", "label": "Anime"},
				map[string]any{"id": 4, "kind": "show", "path": "/data/old", "label": "Old", "look_only": true},
			}})
			return
		}
		inner.ServeHTTP(w, r)
	})
	return g
}

// An AI app finds the folders and asks for a show into one of them; the
// person sees the folder before approving and the token binds it.
func TestAskForTitleIntoFolder(t *testing.T) {
	g := folderRig(t)
	sent := askBodies(g)
	list, msg, isErr := g.tool("library_folders", map[string]any{"kind": "show"})
	if isErr {
		t.Fatal(msg)
	}
	b, _ := json.Marshal(list["library_folders"])
	if string(b) != `[{"id":2,"name":"TV Shows","kind":"show","path":"/data/series","free_space":0},{"id":3,"name":"Anime","kind":"show","path":"/data/anime","free_space":0}]` {
		t.Fatalf("folders %s", b)
	}
	if all, _, _ := g.tool("library_folders", map[string]any{}); len(all["library_folders"].([]libraryFolder)) != 3 {
		t.Fatalf("all folders %v", all)
	}
	first, msg, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show", "library_folder_id": 3.0})
	if isErr {
		t.Fatal(msg)
	}
	if first["library_folder"] != "Anime" || !strings.Contains(first["will_do"].(string), "Anime") {
		t.Fatalf("summary %v", first)
	}
	tok := first["confirm_token"].(string)
	approve(g, tok)
	g.h.mu.Lock()
	shown := g.h.tokens[tok].shown["library_folder"]
	g.h.mu.Unlock()
	if shown != "Anime" {
		t.Fatalf("approve page folder = %v", shown)
	}
	// The token fits that folder only.
	for _, other := range []map[string]any{
		{"tmdb_id": "1399", "kind": "show", "library_folder_id": 2.0, "confirm_token": tok},
		{"tmdb_id": "1399", "kind": "show", "confirm_token": tok},
	} {
		if _, msg, isErr := g.tool("ask_for_title", other); !isErr || !strings.Contains(msg, "something else") {
			t.Fatalf("%v: %q", other, msg)
		}
	}
	if _, msg, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show", "library_folder_id": 3.0, "confirm_token": tok}); isErr {
		t.Fatal(msg)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0], `"library_folder_id":3`) {
		t.Fatalf("sent %v", *sent)
	}
}

// A folder of another kind, a look-only or missing folder, or one chosen by
// someone who does not manage the Library is refused on the first call.
func TestAskForTitleFolderRefused(t *testing.T) {
	g := folderRig(t)
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"kind": "movie", "library_folder_id": 3.0}, "no movie Library folder 3"},
		{map[string]any{"kind": "show", "library_folder_id": 1.0}, "no show Library folder 1"},
		{map[string]any{"kind": "show", "library_folder_id": 4.0}, "no show Library folder 4"},
		{map[string]any{"kind": "show", "library_folder_id": 99.0}, "library_folders"},
		{map[string]any{"kind": "show", "library_folder_id": "Anime"}, "folder id"},
		{map[string]any{"kind": "show", "library_folder_id": 2.5}, "folder id"},
		{map[string]any{"kind": "show", "library_folder_id": 0.0}, "folder id"},
	} {
		c.args["tmdb_id"] = "1399"
		if _, msg, isErr := g.tool("ask_for_title", c.args); !isErr || !strings.Contains(msg, c.want) {
			t.Errorf("%v: %q", c.args, msg)
		}
	}
	g.who.Role, g.who.Perms = webserver.RoleMember, []webserver.Perm{webserver.PermAsk}
	if _, msg, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show", "library_folder_id": 3.0}); !isErr || !strings.Contains(msg, "manage library") {
		t.Fatalf("member chose a folder: %q", msg)
	}
	if _, _, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show"}); isErr {
		t.Fatal("a member's plain ask was refused")
	}
}
