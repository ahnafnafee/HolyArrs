package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// decide posts the approve or deny button as caller who.
func (g *rig) decide(who webserver.Caller, tok string, allow bool) (int, map[string]any) {
	body := `{"allow": false}`
	if allow {
		body = `{"allow": true}`
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/ai/approvals/"+tok, strings.NewReader(body))
	r.SetPathValue("token", tok)
	r = r.WithContext(webserver.ContextWith(r.Context(), who))
	w := httptest.NewRecorder()
	g.h.decideApproval(w, r)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

// browser is the key's person signed in to HolyArrs in a browser.
func (g *rig) browser() webserver.Caller {
	return webserver.Caller{UserID: g.who.UserID, Name: g.who.Name, Via: "session", Role: g.who.Role, Perms: g.who.Perms}
}

// approve is the person pressing Approve in their browser.
func (g *rig) approve(t *testing.T, tok string) {
	t.Helper()
	if code, m := g.decide(g.browser(), tok, true); code != http.StatusOK || m["approved"] != true {
		t.Fatalf("approve: %d %v", code, m)
	}
}

func (g *rig) firstStep(t *testing.T, args map[string]any) string {
	t.Helper()
	m, text, isErr := g.tool("ask_for_title", args)
	tok, _ := m["confirm_token"].(string)
	if isErr || tok == "" || !strings.HasSuffix(m["approve_at"].(string), "/ai/approve") {
		t.Fatalf("first step: %v %q", m, text)
	}
	return tok
}

// The reported attack: the AI app sends back the token it was given. It
// must wait for the person; nothing is asked for and the token stays.
func TestAIKeyCannotApproveItsOwnAction(t *testing.T) {
	g := newRig(t)
	args := map[string]any{"tmdb_id": "693134", "kind": "movie"}
	tok := g.firstStep(t, args)
	for i := 0; i < 3; i++ {
		_, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "693134", "kind": "movie", "confirm_token": tok})
		if !isErr || !strings.Contains(text, "not approved") || g.asked != 0 {
			t.Fatalf("self-approval went through: %v %q asked=%d", isErr, text, g.asked)
		}
	}
	// Asking whether it is approved yet costs no action from the hourly limit.
	if n := len(g.h.Acts[g.who.KeyID]); n != 0 {
		t.Fatalf("waiting calls counted as actions: %d", n)
	}
	g.approve(t, tok)
	_, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "693134", "kind": "movie", "confirm_token": tok})
	if isErr || g.asked != 1 {
		t.Fatalf("approved ask failed: %q asked=%d", text, g.asked)
	}
	// Used once only.
	if _, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "693134", "kind": "movie", "confirm_token": tok}); !isErr || !strings.Contains(text, "unknown") || g.asked != 1 {
		t.Fatalf("replay: %v %q asked=%d", isErr, text, g.asked)
	}
}

// Only the key's person, in a browser, can approve; nothing else.
func TestApproveOnlyFromThePersonsBrowser(t *testing.T) {
	g := newRig(t)
	tok := g.firstStep(t, map[string]any{"tmdb_id": "1", "kind": "movie"})
	other := g.browser()
	other.UserID = 8
	callers := map[string]webserver.Caller{
		"the AI key itself":         g.who,
		"a full-scope API key":      {UserID: g.who.UserID, Via: "api_key", KeyID: 9, Scopes: []string{webserver.ScopeAll}, Perms: webserver.AllPerms},
		"local network, no sign-in": {UserID: g.who.UserID, Via: "local_network", Perms: webserver.AllPerms},
		"a plugin":                  {UserID: g.who.UserID, Via: "plugin", Perms: webserver.AllPerms},
		"another person's browser":  other,
	}
	for name, who := range callers {
		if code, _ := g.decide(who, tok, true); code == http.StatusOK {
			t.Errorf("%s approved the action", name)
		}
	}
	if _, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "1", "kind": "movie", "confirm_token": tok}); !isErr || g.asked != 0 {
		t.Fatalf("went through after refused approvals: %q", text)
	}
	// Another person can't see it in their list either.
	r := httptest.NewRequest(http.MethodGet, "/api/v1/ai/approvals", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), other))
	w := httptest.NewRecorder()
	g.h.listApprovals(w, r)
	if strings.Contains(w.Body.String(), tok) {
		t.Fatal("another person sees the token")
	}
	// The person sees it, with what it is.
	r = httptest.NewRequest(http.MethodGet, "/api/v1/ai/approvals", nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), g.browser()))
	w = httptest.NewRecorder()
	g.h.listApprovals(w, r)
	if !strings.Contains(w.Body.String(), tok) || !strings.Contains(w.Body.String(), "Looked Up") || !strings.Contains(w.Body.String(), "test key") {
		t.Fatalf("own list: %s", w.Body.String())
	}
}

// One approval covers one title and one key, and denied or old tokens are gone.
func TestApprovalBoundAndDenyAndExpiry(t *testing.T) {
	g := newRig(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	g.h.SetClock(func() time.Time { return now })

	tok := g.firstStep(t, map[string]any{"tmdb_id": "1", "kind": "movie"})
	g.approve(t, tok)
	if _, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "2", "kind": "movie", "confirm_token": tok}); !isErr || !strings.Contains(text, "something else") {
		t.Fatalf("approval for title 1 asked for title 2: %q", text)
	}
	otherKey := g.who
	otherKey.KeyID = 4
	if res, _ := g.h.callTool(g.request(), otherKey, "ask_for_title", map[string]any{"tmdb_id": "1", "kind": "movie", "confirm_token": tok}); res["isError"] != true {
		t.Fatal("another key of the same person used the approval")
	}
	if g.asked != 0 {
		t.Fatalf("asked=%d", g.asked)
	}

	denied := g.firstStep(t, map[string]any{"tmdb_id": "3", "kind": "movie"})
	if code, _ := g.decide(g.browser(), denied, false); code != http.StatusOK {
		t.Fatal("deny failed")
	}
	if _, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "3", "kind": "movie", "confirm_token": denied}); !isErr || !strings.Contains(text, "denied") {
		t.Fatalf("denied token: %q", text)
	}
	if code, _ := g.decide(g.browser(), denied, true); code != http.StatusNotFound {
		t.Fatal("a denied token was approved afterwards")
	}

	old := g.firstStep(t, map[string]any{"tmdb_id": "4", "kind": "movie"})
	now = now.Add(confirmFor + time.Second)
	if code, _ := g.decide(g.browser(), old, true); code != http.StatusNotFound {
		t.Fatal("an expired token was approved")
	}
	if g.asked != 0 {
		t.Fatalf("asked=%d", g.asked)
	}
}

// One key can only have a few actions waiting, so it can't fill the store
// for everyone or bury the approve page.
func TestWaitingActionsCappedPerKey(t *testing.T) {
	g := newRig(t)
	for i := 0; i < waitingPerKey; i++ {
		g.firstStep(t, map[string]any{"tmdb_id": strconv.Itoa(100 + i), "kind": "movie"})
	}
	if _, text, isErr := g.tool("ask_for_title", map[string]any{"tmdb_id": "999", "kind": "movie"}); !isErr || !strings.Contains(text, "too many actions from this key") {
		t.Fatalf("over the cap: %v %q", isErr, text)
	}
	other := g.who
	other.KeyID = 4
	if res, _ := g.h.callTool(g.request(), other, "ask_for_title", map[string]any{"tmdb_id": "999", "kind": "movie"}); res["isError"] == true {
		t.Fatal("another key was blocked by this one")
	}
}
