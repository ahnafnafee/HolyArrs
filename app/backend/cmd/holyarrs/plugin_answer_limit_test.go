package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// countedBody counts how much of a request body the app read.
type countedBody struct {
	io.Reader
	n int64
}

func (c *countedBody) Read(b []byte) (int, error) {
	n, err := c.Reader.Read(b)
	c.n += int64(n)
	return n, err
}

// A plugin page of several MB opens. Only a plugin's own answers get the
// larger limit: other callers are refused before their body is read, and
// every other route keeps the 1 MB limit.
func TestPluginAnswerLimit(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	reg := newPluginHooks()
	t.Cleanup(func() { sources.PluginTransport = nil })
	a := buildHandlers(services{Store: st, Queue: jobs.New(st, jobs.Options{Workers: 1}), Metadata: metadata.Lab(), Version: "test",
		Auth: accounts.New(st, accounts.Options{Vault: v}), Secrets: v, PluginHooks: reg})
	h := routes(a, config{})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	t.Cleanup(cancel) // the stub plugin stops before the server closes
	jar, _ := cookiejar.New(nil)
	owner := &signedIn{t: t, base: srv.URL, c: &http.Client{Jar: jar}}
	var setup struct {
		CSRF string `json:"csrf"`
	}
	decodeJSON(t, owner.call("POST", "/api/v1/auth/setup", `{"name":"luis","password":"long enough pass 123"}`, 201), &setup)
	owner.csrf = setup.CSRF
	tok := accounts.IssuePluginToken("bigpage", []string{"pages.add"})
	t.Cleanup(func() { accounts.RevokePluginToken("bigpage"); reg.Drop("bigpage") })
	p := stubPlugin{t: t, base: srv.URL, tok: tok}

	page := bytes.Repeat([]byte("<p>row</p>\n"), 5<<20/11)
	if code, b := p.do("PUT", "/api/v1/plugin-hooks/pages", []hooks.Page{{ID: "list", Title: "List", File: "index.html"}}); code != http.StatusNoContent {
		t.Fatalf("declare: %d %s", code, b)
	}
	p.serve(ctx, "pages", func(hooks.Job) any { return hooks.FeedAnswer{Status: 200, Body: page} })
	waitProvider(t, reg, hooks.Pages, "bigpage")
	var open struct{ URL string }
	_ = json.Unmarshal(owner.call("POST", "/api/v1/plugin-pages/bigpage/list/open", "", 200), &open)
	resp, err := http.Get(srv.URL + open.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || bytes.Count(got, []byte("<p>row</p>")) != bytes.Count(page, []byte("<p>row</p>")) {
		t.Fatalf("page of %d bytes: status %d, got %d bytes", len(page), resp.StatusCode, len(got))
	}

	const answers = "/api/v1/plugin-hooks/pages"
	for _, c := range []struct {
		name, path, tok string
		size            int
		want            int
		unread          bool
	}{
		{"plugin over the answer limit", answers, tok, 21 << 20, http.StatusRequestEntityTooLarge, false},
		{"signed out", answers, "", 5 << 20, http.StatusUnauthorized, true},
		{"wrong token", answers, "nope", 5 << 20, http.StatusUnauthorized, true},
		{"plugin on another route", "/api/v1/titles", tok, 2 << 20, http.StatusRequestEntityTooLarge, true},
	} {
		body := &countedBody{Reader: strings.NewReader(`{"job":"x","data":"` + strings.Repeat("a", c.size) + `"}`)}
		req := httptest.NewRequest(http.MethodPost, c.path, body)
		req.ContentLength = int64(c.size)
		req.RemoteAddr = "127.0.0.1:4000" // plugin tokens work only from this machine
		if c.tok != "" {
			req.Header.Set("Authorization", "Bearer "+c.tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want || c.unread && body.n != 0 {
			t.Errorf("%s: status %d, want %d; %d bytes read", c.name, rec.Code, c.want, body.n)
		}
	}
}
