package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Library access per person (#1346): a part hidden from a person answers
// as if it were not there, on its own routes and in every mixed list.

// hideFor gives ana every permission (so every route is hers to try) and
// hides the parts from her, through the users API.
func (k *kidRig) hideFor(t *testing.T, hidden ...string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"hidden_parts": hidden})
	k.owner.call("PUT", fmt.Sprintf("/api/v1/users/%d", k.ana.id), string(b), 200)
	if err := k.st.Write(context.Background(), func(tx *sql.Tx) error {
		all, _ := json.Marshal(webserver.AllPerms)
		_, err := tx.Exec("UPDATE users SET perms = ? WHERE id = ?", string(all), k.ana.id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// send makes one request as s, whatever its status.
func (s *signedIn) send(method, path, body string) (int, string) {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(accounts.CSRFHeader, s.csrf)
	c := *s.c
	c.Timeout = 15 * time.Second
	resp, err := c.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

var pathParam = regexp.MustCompile(`\{[a-z_]+(\.\.\.)?\}`)

// TestHiddenPartRoutesAre404 walks the whole route table: every route a
// hidden part owns, and every title route of a title in it, answers 404.
func TestHiddenPartRoutesAre404(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		part  parts.Part
		title string // a Library title of the part
	}{{parts.Movies, "Paper Kite"}, {parts.Shows, "Harbor Friends"}, {parts.Music, "Loud Static"}} {
		t.Run(string(c.part), func(t *testing.T) {
			t.Parallel()
			k := newKidRig(t)
			k.hideFor(t, string(c.part))
			id := fmt.Sprint(k.ids[c.title])
			who := webserver.Caller{Role: webserver.RoleMember, Perms: webserver.AllPerms}
			checked := 0
			for pattern, owner := range parts.Routes() {
				byTitle := owner == parts.ByTitle
				if owner != parts.Of(c.part) && !byTitle {
					continue
				}
				method, path, _ := strings.Cut(pattern, " ")
				if byTitle && !strings.Contains(path, "/titles/{id}") {
					continue
				}
				if need, known := accounts.RoutePerms[pattern]; !known || !who.Has(need) {
					continue // the permission gate answers first
				}
				path = strings.Replace(path, "{id}", id, 1)
				path = pathParam.ReplaceAllString(path, "1")
				if strings.HasSuffix(path, "/") {
					path += "api/v3/system/status"
				}
				code, body := k.ana.send(method, path, "{}")
				if code != http.StatusNotFound {
					t.Errorf("%s (%s): %d, want 404: %.200s", pattern, path, code, body)
				}
				checked++
			}
			if checked < 5 {
				t.Fatalf("only %d routes checked", checked)
			}
			// The owner keeps the part, and ana keeps the others.
			k.owner.call("GET", "/api/v1/titles/"+id, "", 200)
			other := map[parts.Part]string{parts.Movies: "Harbor Friends", parts.Shows: "Paper Kite", parts.Music: "Paper Kite"}[c.part]
			k.ana.call("GET", fmt.Sprintf("/api/v1/titles/%d", k.ids[other]), "", 200)
		})
	}
}

// TestHiddenPartLeavesMixedLists: with Movies hidden, no list ana reads
// names a movie: Library, Home, Calendar, search, Explore, people,
// requests and the rest of the GET routes she may use.
func TestHiddenPartLeavesMixedLists(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	// Someone else asks for a movie and a show, so Requests has both.
	k.owner.call("POST", "/api/v1/asks", `{"id":"tmdb:4111","kind":"movie"}`, 201)
	k.hideFor(t, "movies")
	movieNames := []string{}
	for _, m := range kidMovies {
		movieNames = append(movieNames, m.name)
	}
	queries := map[string][]string{
		"/api/v1/titles":             {"", "?grid", "?q=Paper"},
		"/api/v1/search":             {"?q=paper", "?q=drama"},
		"/api/v1/search/suggest":     {"?q=pa", "?q=su"},
		"/api/v1/metadata/search":    {"?q=any"},
		"/api/v1/discover":           {"?row=trending", "?row=popular", "?row=upcoming", "?row=genre&g=Drama"},
		"/api/v1/asks":               {"", "?mine=1"},
		"/api/v1/calendar":           {"", "?titles=all"},
		"/api/v1/downloads/view":     {"", "?asked=1"},
		"/api/v1/explore/browse/row": {"?type=all"},
	}
	ok := map[string]bool{}
	for pattern, need := range accounts.RoutePerms {
		method, path, _ := strings.Cut(pattern, " ")
		if method != "GET" || !strings.HasPrefix(path, "/api/v1/") || strings.Contains(path, "{") {
			continue
		}
		if owner, _ := parts.RouteOwner(pattern); owner == parts.Of(parts.Movies) {
			continue // the route sweep covers these
		}
		if need != webserver.PermAsk && string(need) != "signed_in" && string(need) != "self" && need != webserver.PermApprove {
			continue
		}
		qs := queries[path]
		if qs == nil {
			qs = []string{""}
		}
		for _, q := range qs {
			k.api.discover.ResetHits()
			code, body := k.ana.send("GET", path+q, "")
			if code < 200 || code > 299 {
				continue
			}
			ok[pattern] = true
			for _, n := range movieNames {
				if strings.Contains(body, n) {
					t.Errorf("%s%s names the movie %q: %.300s", path, q, n, body)
				}
			}
		}
	}
	for _, must := range []string{"GET /api/v1/titles", "GET /api/v1/home", "GET /api/v1/calendar", "GET /api/v1/search",
		"GET /api/v1/search/suggest", "GET /api/v1/discover", "GET /api/v1/asks", "GET /api/v1/downloads/view"} {
		if !ok[must] {
			t.Errorf("%s never answered 2xx, so it was not checked", must)
		}
	}
	// A hidden kind cannot be asked for either.
	k.ana.call("POST", "/api/v1/asks", `{"id":"tmdb:4111","kind":"movie"}`, 403)
}

// TestHiddenPartAPIKeyAndArtwork: an API key of the person carries their
// Library access, and a title's server picture follows the title (Kid
// limit and hidden part alike).
func TestHiddenPartAPIKeyAndArtwork(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	k.hideFor(t, "movies")
	var key struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(k.ana.call("POST", "/api/v1/auth/keys", `{"label":"tv","scopes":["all"]}`, 201), &key)
	get := func(path string) (int, string) {
		req, _ := http.NewRequest("GET", k.srv.URL+path, nil)
		req.Header.Set(accounts.APIKeyHeader, key.Key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := get(fmt.Sprintf("/api/v1/titles/%d", k.ids["Paper Kite"])); code != 404 {
		t.Fatalf("key reads a hidden movie: %d %.200s", code, body)
	}
	if code, body := get("/api/v1/titles"); code != 200 || strings.Contains(body, "Paper Kite") || !strings.Contains(body, "Harbor Friends") {
		t.Fatalf("key's Library: %d %.300s", code, body)
	}
	// Artwork: no stored picture in this rig, so anything but 404 would
	// need the cache; the gate must answer 404 before it is asked.
	for _, c := range []struct {
		who  *signedIn
		path string
	}{
		{k.ana, "/api/v1/artwork/img/title-logo/movie-4102/500.png"},
		{k.kai, "/api/v1/artwork/img/title-logo/movie-4204/500.png"},
	} {
		if code, _ := c.who.send("GET", c.path, ""); code != 404 {
			t.Errorf("%s: %d, want 404", c.path, code)
		}
	}
	if got := k.api.mf.KidAllowed(context.Background(), accounts.KidMax(withCaller(webserver.Caller{Role: webserver.RoleMember, HiddenParts: []string{"movies"}})),
		[]ratingRef{{Kind: "movie", TMDBID: "4102"}, {Kind: "show", TMDBID: "4121"}}, 0); got[0] || !got[1] {
		t.Fatalf("KidAllowed with Movies hidden: %v", got)
	}
}

func withCaller(c webserver.Caller) *http.Request {
	r, _ := http.NewRequest("GET", "/", nil)
	return r.WithContext(webserver.ContextWith(r.Context(), c))
}

// TestHiddenPartMCPTools: AI tools replay routes as the person, so a
// hidden movie never shows through them.
func TestHiddenPartMCPTools(t *testing.T) {
	f := newAIFix(t)
	f.turnOn(true)
	addTitleFor(t, f.s, "Hidden Harbor Film")
	if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE users SET hidden_parts = '["movies"]' WHERE name = 'ana'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, args string }{
		{"library_lookup", `{"name":"Hidden Harbor Film"}`},
	} {
		m, msg := f.tool(f.memKey, c.name, c.args)
		b, _ := json.Marshal(m)
		if strings.Contains(string(b)+msg, "Hidden Harbor Film") {
			t.Errorf("%s shows the hidden movie: %s %s", c.name, b, msg)
		}
		m, msg = f.tool(f.ownKey, c.name, c.args)
		if b, _ := json.Marshal(m); !strings.Contains(string(b), "Hidden Harbor Film") {
			t.Errorf("owner's %s misses the movie: %s %s", c.name, b, msg)
		}
	}
}

// TestInviteCarriesLibraryAccess: an invite link's Library access goes to
// the person who joins; unknown parts drop; /parts marks it for them only.
func TestInviteCarriesLibraryAccess(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	var inv struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(k.owner.call("POST", "/api/v1/users/invites", `{"hidden_parts":["music","sources","movies"]}`, 201), &inv)
	if got := string(k.owner.call("GET", "/api/v1/users/invites", "", 200)); !strings.Contains(got, `"hidden_parts":["movies","music"]`) {
		t.Fatalf("invites: %s", got)
	}
	jar, _ := cookiejar.New(nil)
	b := &signedIn{t: t, base: k.srv.URL, c: &http.Client{Jar: jar}}
	b.call("POST", "/api/v1/auth/invites/"+strings.TrimPrefix(inv.Path, "/invite/"), `{"name":"mia","password":"a long test passphrase"}`, 201)
	var users struct {
		Users []struct {
			Name        string   `json:"name"`
			HiddenParts []string `json:"hidden_parts"`
		} `json:"users"`
	}
	_ = json.Unmarshal(k.owner.call("GET", "/api/v1/users", "", 200), &users)
	found := false
	for _, u := range users.Users {
		if u.Name == "mia" {
			found = strings.Join(u.HiddenParts, ",") == "movies,music"
		}
		if u.Name == "luis" && len(u.HiddenParts) != 0 {
			t.Fatalf("owner has hidden parts: %v", u.HiddenParts)
		}
	}
	if !found {
		t.Fatalf("mia did not get the link's Library access: %+v", users.Users)
	}
	partsBody := func(s *signedIn) string { return string(s.call("GET", "/api/v1/parts", "", 200)) }
	if got := partsBody(b); !strings.Contains(got, `"hidden_for_you":true`) {
		t.Fatalf("mia's parts: %s", got)
	}
	if got := partsBody(k.owner); strings.Contains(got, "hidden_for_you") {
		t.Fatalf("owner's parts: %s", got)
	}
}
