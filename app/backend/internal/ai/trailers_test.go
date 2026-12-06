package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// testTrailersURL is a YouTube video server address as the trailer pass
// keeps one: a signed link, longer than TextMax.
const testTrailersURL = "https://rr---.googlevideo.com/videoplayback?expire=1893456789&ip=203.0.113.7&ip6=2001%3Adb8%3A85a3%3A8a3%3A370%3A7334%3A8a2e%3A1223&mv=m&mvi=4&pl=24&initrate=2500000&mt=1767225600&mh=1a2b3c4d5e6f708192a3b4c5d6e7f809&mm=31&ms=au&mtag=cbq&mn=arrs-video-server&pcm2codecs=&potcl=90000&id=0123456789abcdef0123456789abcdef01234567&itag=22&source=holyarrs&vprv=1&mime=video%2Fmp4&ns=example-signature&rn=10&rateb=250000&dur=98.1&lmt=1767225000000000&c=ANDROID_VR2&cver=1.20260101.00.00"

// newTrailersRig is newRig with the trailer batch route answered:
// movie:603 has a kept stream, everything else does not.
func newTrailersRig(t *testing.T) *rig {
	t.Helper()
	g := newRig(t)
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/trailer/batch" {
			webserver.Fail(w, http.StatusNotFound, "no such route")
			return
		}
		streams := map[string]any{}
		if ids := r.URL.Query().Get("ids"); strings.Contains(ids, "movie:603") {
			streams["movie:603"] = map[string]any{
				"type": "hls", "url": testTrailersURL, "mp4_url": testTrailersURL + "&itag=18", "mp4_audio": true,
				"width": 1920, "height": 1080, "audio": true, "key": "abc123",
				"proxy_url": "/api/v1/trailer/stream/xyz/manifest.m3u8",
				"duration":  98.0, "peak": 12.5, "expires_at": "2026-01-02T00:00:00Z",
			}
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"streams": streams, "videos": map[string]any{}, "pending": []string{}})
	})
	return g
}

// toolRun is one tool's answer before Tidy, for shaping checks.
func (g *rig) toolRun(t *testing.T, name string, args map[string]any) any {
	t.Helper()
	var spec toolSpec
	for _, s := range g.h.tools() {
		if s.name == name {
			spec = s
			break
		}
	}
	if spec.run == nil {
		t.Fatalf("no tool called %s", name)
	}
	out, err := spec.run(g.h, g.request(), g.who, args)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func TestMCPTrailersShaping(t *testing.T) {
	g := newTrailersRig(t)
	out, _ := g.toolRun(t, "trailers", map[string]any{"titles": []any{
		map[string]any{"kind": "show", "tmdb_id": "1399"},
		map[string]any{"kind": "movie", "tmdb_id": "603"},
		map[string]any{"kind": "movie", "tmdb_id": "603"}, // a repeat is one entry
	}}).(map[string]any)
	l, _ := out["trailers"].([]any)
	if len(l) != 2 {
		t.Fatalf("want 2 entries in request order (the repeat dropped), got %d: %v", len(l), out)
	}
	first, _ := l[0].(map[string]any)
	if first["kind"] != "show" || first["tmdb_id"] != "1399" || first["found"] != false {
		t.Fatalf("first: %v", first)
	}
	if note, _ := first["error"].(string); !strings.Contains(note, "noted for the next trailer pass") {
		t.Fatalf("missing note: %v", first)
	}
	second, _ := l[1].(map[string]any)
	if second["kind"] != "movie" || second["tmdb_id"] != "603" || second["found"] != true {
		t.Fatalf("second: %v", second)
	}
	if second["type"] != "hls" || second["url"] != testTrailersURL || second["key"] != "abc123" || second["audio"] != true {
		t.Fatalf("stream fields: %v", second)
	}
	// The relay path comes back as a full link, at the address the app used.
	wantProxy := "http://example.com/api/v1/trailer/stream/xyz/manifest.m3u8"
	if second["proxy_url"] != wantProxy {
		t.Fatalf("proxy_url %v, want %v", second["proxy_url"], wantProxy)
	}
}

func TestMCPTrailersBadInput(t *testing.T) {
	g := newTrailersRig(t)
	many := make([]any, 41)
	for i := range many {
		many[i] = map[string]any{"kind": "movie", "tmdb_id": "1"}
	}
	cases := []struct {
		name string
		args map[string]any
	}{
		{"no titles", map[string]any{}},
		{"empty list", map[string]any{"titles": []any{}}},
		{"not a list", map[string]any{"titles": "movie:603"}},
		{"41 titles", map[string]any{"titles": many}},
		{"bad kind", map[string]any{"titles": []any{map[string]any{"kind": "music", "tmdb_id": "603"}}}},
		{"non-digit id", map[string]any{"titles": []any{map[string]any{"kind": "movie", "tmdb_id": "60a"}}}},
		{"no id", map[string]any{"titles": []any{map[string]any{"kind": "movie"}}}},
	}
	for _, c := range cases {
		_, msg, isErr := g.tool("trailers", c.args)
		if !isErr || msg == "" {
			t.Errorf("%s: isError=%v msg=%q, want a plain-words failure", c.name, isErr, msg)
		}
	}
}

func TestMCPTrailersNeedsSee(t *testing.T) {
	g := newTrailersRig(t)
	who := g.who
	who.MCPGroups = []string{"add"}
	r := httptest.NewRequest("POST", "/mcp", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), who))
	res, _ := g.h.callTool(r, who, "trailers", map[string]any{"titles": []any{map[string]any{"kind": "movie", "tmdb_id": "603"}}})
	isErr, _ := res["isError"].(bool)
	text, _ := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if !isErr || !strings.Contains(text, "can't See") {
		t.Fatalf("isError=%v text=%q, want the See group named", isErr, text)
	}
}

// The tool must give the AI the playable links; this is the acceptance
// check for that. Against the plain Tidy it fails: Tidy drops every key
// holding "url" (url, mp4_url, proxy_url) and the top-level "trailers"
// key (it holds "trailer"), so the whole answer is cut to {}, and it
// would cut a kept link at TextMax characters anyway. The trailers tool
// keeps those keys through Tidy (the keep list in tools.go).
func TestMCPTrailersURLSurvivesTidy(t *testing.T) {
	if len(testTrailersURL) <= TextMax {
		t.Fatalf("test url is %d characters, want longer than TextMax (%d)", len(testTrailersURL), TextMax)
	}
	g := newTrailersRig(t)
	_, text, isErr := g.tool("trailers", map[string]any{"titles": []any{map[string]any{"kind": "movie", "tmdb_id": "603"}}})
	if isErr {
		t.Fatalf("isError: %s", text)
	}
	// The text is JSON; the link may be there with JSON escaping, so
	// decode it and check the fields the AI reads.
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatalf("result text is not JSON: %v", err)
	}
	l, _ := m["trailers"].([]any)
	e, _ := l[0].(map[string]any)
	if e["url"] != testTrailersURL {
		t.Fatalf("the trailer url is not in the tool result as sent to the AI; got: %v", e)
	}
	if e["mp4_url"] != testTrailersURL+"&itag=18" {
		t.Fatalf("the mp4 url is not in the tool result as sent to the AI; got: %v", e)
	}
	if p, _ := e["proxy_url"].(string); !strings.Contains(p, "/api/v1/trailer/stream/xyz/manifest.m3u8") {
		t.Fatalf("the proxy url is not in the tool result as sent to the AI; got: %v", e)
	}
}

// Trailers are hidden where every call would be refused: only Music on
// (it has no trailers) and Kid accounts; one of Movies or TV shows is enough.
func TestMCPTrailersShownWhenTheyCanPlay(t *testing.T) {
	g := newRig(t)
	g.partsOff[parts.Movies], g.partsOff[parts.Shows] = true, true
	if has(g.toolNames(), "trailers") {
		t.Fatal("shown with only Music on")
	}
	g.partsOff[parts.Shows] = false
	if !has(g.toolNames(), "trailers") {
		t.Fatal("hidden with TV shows on")
	}
	g.who.Role = webserver.RoleMember
	g.who.MaxRating = "PG"
	if has(g.toolNames(), "trailers") {
		t.Fatal("shown to a Kid account")
	}
	if _, text, isErr := g.tool("trailers", map[string]any{"titles": []any{map[string]any{"kind": "movie", "tmdb_id": "603"}}}); !isErr || !strings.Contains(text, "Kid") {
		t.Fatalf("Kid call: %v %q", isErr, text)
	}
}
