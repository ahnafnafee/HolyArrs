package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// askBodies records what ask_for_title sends to the Requests route.
func askBodies(g *rig) *[]string {
	var sent []string
	inner := g.h.Inner
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/asks" {
			b, _ := io.ReadAll(r.Body)
			sent = append(sent, string(b))
		}
		inner.ServeHTTP(w, r)
	})
	return &sent
}

func approve(g *rig, tok string) {
	g.h.mu.Lock()
	defer g.h.mu.Unlock()
	t := g.h.tokens[tok]
	t.approved = true
	g.h.tokens[tok] = t
}

func TestAskChosenSeasonsAndEpisodes(t *testing.T) {
	g := newRig(t)
	sent := askBodies(g)
	args := func(tok string, seasons []any, episodes ...any) map[string]any {
		a := map[string]any{"tmdb_id": "1399", "kind": "show", "seasons": seasons, "episodes": episodes}
		if tok != "" {
			a["confirm_token"] = tok
		}
		return a
	}
	first, msg, isErr := g.tool("ask_for_title", args("", []any{2.0, 1.0, 2.0}, "s03e02", "S3E1", "S01E05"))
	if isErr {
		t.Fatal(msg)
	}
	// A season asked whole covers its single episodes.
	const want = "S01 · S02 · S03E01 · S03E02"
	if first["choice"] != want || !strings.Contains(first["will_do"].(string), want) {
		t.Fatalf("summary = %v", first)
	}
	tok := first["confirm_token"].(string)
	approve(g, tok)
	g.h.mu.Lock()
	shown := g.h.tokens[tok].shown["choice"]
	g.h.mu.Unlock()
	if shown != want {
		t.Fatalf("approve page choice = %v", shown)
	}
	// The token fits the approved choice only.
	for _, other := range []map[string]any{
		args(tok, []any{1.0, 2.0, 4.0}, "S03E01", "S03E02"),
		args(tok, []any{1.0, 2.0}, "S03E01", "S03E03"),
		args(tok, []any{1.0, 2.0}),
		{"tmdb_id": "1399", "kind": "show", "confirm_token": tok},
	} {
		if _, msg, isErr := g.tool("ask_for_title", other); !isErr || !strings.Contains(msg, "something else") {
			t.Fatalf("%v: %q", other, msg)
		}
	}
	if len(*sent) != 0 {
		t.Fatalf("asked before the right call: %v", *sent)
	}
	// The same choice written another way is the same choice.
	if _, msg, isErr := g.tool("ask_for_title", args(tok, []any{1.0, 2.0}, "S03E02", "S03E01")); isErr {
		t.Fatal(msg)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte((*sent)[0]), &body); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(body)
	if string(b) != `{"episodes":[{"episodes":[1,2],"season":3}],"id":"tmdb:1399","kind":"show","seasons":[1,2]}` {
		t.Fatalf("sent %s", b)
	}
}

// A choice that can't be read is refused, never widened to the whole show.
func TestAskChoiceRefused(t *testing.T) {
	g := newRig(t)
	many := []any{}
	for i := range askPartsMax + 1 {
		many = append(many, float64(i))
	}
	for _, a := range []map[string]any{
		{"kind": "movie", "seasons": []any{1.0}},
		{"kind": "show", "seasons": 1.0},
		{"kind": "show", "seasons": []any{"1"}},
		{"kind": "show", "seasons": []any{1.5}},
		{"kind": "show", "seasons": []any{-1.0}},
		{"kind": "show", "seasons": many},
		{"kind": "show", "episodes": "S01E01"},
		{"kind": "show", "episodes": []any{"1x01"}},
		{"kind": "show", "episodes": []any{"S01E00"}},
		{"kind": "show", "season": 1.0},
		{"kind": "show", "episode": "S01E01"},
	} {
		a["tmdb_id"] = "1399"
		if m, _, isErr := g.tool("ask_for_title", a); !isErr {
			t.Errorf("%v accepted: %v", a, m)
		}
	}
}

// A season or episode the show does not have is refused on the first call,
// before the person is asked to approve it.
func TestAskChoiceCheckedAgainstShow(t *testing.T) {
	g := newRig(t)
	inner := g.h.Inner
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/metadata/show/1399" {
			webserver.WriteJSON(w, http.StatusOK, map[string]any{"name": "Game of Thrones", "seasons": []any{
				map[string]any{"number": 0, "episode_count": 3}, map[string]any{"number": 1, "episode_count": 10}, map[string]any{"number": 2, "episode_count": 0}}})
			return
		}
		inner.ServeHTTP(w, r)
	})
	for _, c := range []struct {
		seasons  []any
		episodes []any
		want     string
	}{
		{[]any{9.0}, nil, "no season 9"},
		{nil, []any{"S07E01"}, "no season 7"},
		{nil, []any{"S01E11"}, "season 1 has 10 episodes"},
	} {
		_, msg, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show", "seasons": c.seasons, "episodes": c.episodes})
		if !isErr || !strings.Contains(msg, c.want) {
			t.Errorf("%v %v: %q", c.seasons, c.episodes, msg)
		}
	}
	// Specials, the last episode, and a season whose count is not known yet pass.
	if m, msg, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1399", "kind": "show", "seasons": []any{0.0}, "episodes": []any{"S01E10", "S02E40"}}); isErr || m["choice"] != "S00 · S01E10 · S02E40" {
		t.Fatalf("%v %q", m, msg)
	}
}
