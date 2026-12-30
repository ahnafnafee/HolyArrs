package hooks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// An open page keeps its address: the app's page renews it for the person who
// opened it, also after their device slept or HolyArrs restarted, and nobody
// else can take or read a link in use.
func TestPageLinkIsKeptWhileOpen(t *testing.T) {
	g := newRig(t, map[string][]string{"player": {"pages.add"}})
	stub(t, g.h.Reg.Broker, "player", Pages, func(Job) Answer {
		raw, _ := json.Marshal(FeedAnswer{Status: 200, Body: []byte("x")})
		return Answer{Data: raw}
	})
	register := func() {
		t.Helper()
		if w := g.do(plug("player"), "PUT", "/api/v1/plugin-hooks/pages", `[{"id":"p","title":"P","file":"p.html"},{"id":"q","title":"Q","file":"q.html"}]`); w.Code != http.StatusNoContent {
			t.Fatal(w.Code, w.Body)
		}
	}
	register()
	allow := "everyone"
	g.h.Access = func(string, string) (string, bool) { return allow, false }
	in := map[int64]bool{5: true, 6: true}
	g.h.Viewer = func(r *http.Request) func() (webserver.Caller, bool) {
		who, _ := webserver.From(r.Context())
		return func() (webserver.Caller, bool) { return who, in[who.UserID] }
	}
	var passed time.Duration
	start := time.Now()
	g.h.pageToks.now = func() time.Time { return start.Add(passed) }
	member := &webserver.Caller{Via: "session", UserID: 5, Role: webserver.RoleMember}
	other := &webserver.Caller{Via: "session", UserID: 6, Role: webserver.RoleMember}
	open := func(who *webserver.Caller) string {
		t.Helper()
		var out struct{ URL string }
		w := g.do(who, "POST", "/api/v1/plugin-pages/player/p/open", "")
		if _ = json.Unmarshal(w.Body.Bytes(), &out); out.URL == "" {
			t.Fatalf("open: %d %s", w.Code, w.Body)
		}
		return strings.Split(out.URL, "/")[4]
	}
	link := open(member)
	url := "/api/v1/plugin-page-files/" + link + "/p.html"
	keep := func(what string, who *webserver.Caller, pg, link string, want bool) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"keep": link})
		w := g.do(who, "POST", "/api/v1/plugin-pages/player/"+pg+"/open", string(body))
		if (w.Code == http.StatusOK) != want || (want && !strings.Contains(w.Body.String(), `/`+link+`/p.html"`)) {
			t.Errorf("%s: keep answered %d %s, want kept %v", what, w.Code, w.Body, want)
		}
	}
	load := func(what string, want bool) {
		t.Helper()
		w := httptest.NewRecorder()
		g.mux.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if (w.Code == http.StatusOK) != want {
			t.Errorf("%s: %d, want loading %v", what, w.Code, want)
		}
	}
	for range 5 {
		passed += 4 * time.Minute
		keep("still open", member, "p", link, true)
	}
	load("twenty minutes open", true)
	if n := len(g.h.pageToks.m); n != 1 {
		t.Errorf("%d links after renewing one", n)
	}
	keep("somebody else, while open", other, "p", link, false)
	keep("the owner, who did not open it", owner, "p", link, false)
	keep("for another page", member, "q", link, false)
	load("after everybody else asked", true)

	passed += 48 * time.Hour
	load("asleep for two days, before renewing", false)
	open(other) // another open tidies old links away
	keep("woke up", member, "p", link, true)
	load("after waking up", true)

	g.h.pageToks = newStreams()
	g.h.pageToks.now = func() time.Time { return start.Add(passed) }
	load("HolyArrs restarted, before renewing", false)
	keep("restarted", member, "p", link, true)
	load("after the restart", true)

	for _, odd := range []string{"x", "hms_", "hms_short", link + "A", strings.ToLower(link), "../" + link, link + "/p.html", strings.Repeat("A", 900)} {
		keep("not a link: "+odd, member, "p", odd, false)
	}

	ended := g.h.pageToks.m[link] // the sign-in the page was opened with
	ended.viewer = func() (webserver.Caller, bool) { return webserver.Caller{}, false }
	g.h.pageToks.m[link] = ended
	load("signed out and in again in another tab, before renewing", false)
	keep("signed in again", member, "p", link, true)
	load("after signing in again", true)

	g.h.Reg.Drop("player")
	keep("the plugin stopped", member, "p", link, false)
	register()
	keep("the plugin is back", member, "p", link, true)

	allow = "admins"
	load("no longer let in", false)
	keep("no longer let in", member, "p", link, false)
	allow = "everyone"
	in[5] = false
	load("signed out", false)
	in[5] = true
	passed += streamLife + time.Second
	load("closed, ten minutes on", false)
}

// A link somebody else starts again after it ended opens the page with their
// own rights, never with those of the person who had it.
func TestPageLinkStartsAgainWithTheAskersRights(t *testing.T) {
	s := newStreams()
	start := time.Now()
	s.now = func() time.Time { return start }
	as := func(id int64) stream {
		return stream{plugin: "p", ref: "p", person: id, viewer: func() (webserver.Caller, bool) { return webserver.Caller{UserID: id}, true }}
	}
	tok, _ := s.add(as(1))
	start = start.Add(streamLife + time.Second)
	if _, ok := s.renew(tok, as(2)); !ok {
		t.Fatal("an ended link did not start again")
	}
	v, ok := s.open(tok)
	if who, _ := v.viewer(); !ok || who.UserID != 2 {
		t.Errorf("opens as %d", who.UserID)
	}
	if _, ok := s.renew(tok, as(1)); ok {
		t.Error("a link in use changed hands")
	}
}
