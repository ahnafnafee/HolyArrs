package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TestMetadataReviewsTraktSignIn: with no hand-saved VIP token, the Trakt
// tab uses the Trakt sign-in. A non-VIP sign-in is refused once, the tab
// then stays hidden without asking Trakt again, and the sign-in itself
// (lists, watch history) is kept.
func TestMetadataReviewsTraktSignIn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	s, err := database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	key, _ := secrets.LoadKey(dir, "")
	v, err := secrets.Open(ctx, s, key)
	if err != nil {
		t.Fatal(err)
	}
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/3/genre/movie/list":
			_, _ = w.Write([]byte(`{"genres":[]}`))
		case "/3/movie/11":
			_, _ = w.Write([]byte(`{"id":11,"title":"M11","vote_average":7.8,"vote_count":10}`))
		case "/3/movie/11/reviews":
			_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"results":[]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(tm.Close)
	traktCalls := 0
	tk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traktCalls++
		if r.Header.Get("Authorization") != "Bearer SIGNIN_VIP_FOR_TEST_ONLY" {
			w.WriteHeader(403) // Trakt answers a non-VIP account like this
			return
		}
		switch r.URL.Path {
		case "/search/tmdb/11":
			_, _ = w.Write([]byte(`[{"type":"movie","movie":{"ids":{"trakt":3}}}]`))
		case "/movies/3/ratings":
			_, _ = w.Write([]byte(`{"rating":8.5,"votes":40,"distribution":{"9":40}}`))
		case "/movies/3/watching":
			_, _ = w.Write([]byte(`[]`))
		case "/movies/3/comments/newest":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(tk.Close)
	prov := &metadata.TMDB{BaseURL: tm.URL + "/3", Access: func(context.Context) (string, error) { return "x", nil }, Gap: time.Millisecond}
	srv := httptest.NewServer(buildHandlers(services{Store: s, Metadata: prov, Version: "test", Secrets: v, TraktBase: tk.URL}).Handler())
	t.Cleanup(srv.Close)
	signIn := func(token string) {
		for k, val := range map[string]string{"trakt_oauth_access": token, "trakt_oauth_refresh": "R_FOR_TEST_ONLY",
			"trakt_oauth_expires": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)} {
			if err := v.SetSetting(ctx, metadata.TraktKeyGroup, k, val, database.System); err != nil {
				t.Fatal(err)
			}
		}
	}
	sources := func() int {
		var out rqReviewsView
		if err := json.Unmarshal(rqDo(t, "GET", srv.URL+"/api/v1/metadata/movie/11/reviews", "", 200), &out); err != nil {
			t.Fatal(err)
		}
		return len(out.Sources)
	}
	rqDo(t, "PUT", srv.URL+"/api/v1/settings/trakt-key", `{"key":"cid"}`, 200)
	if n := sources(); n != 1 {
		t.Fatalf("no sign-in: %d sources, want TMDB only", n)
	}

	// A VIP sign-in opens the Trakt tab with no VIP token saved.
	signIn("SIGNIN_VIP_FOR_TEST_ONLY")
	if n := sources(); n != 2 {
		t.Fatalf("VIP sign-in: %d sources, want TMDB and Trakt", n)
	}
	var g rqReviewsView
	if err := json.Unmarshal(rqDo(t, "GET", srv.URL+"/api/v1/metadata/movie/11/reviews?source=trakt", "", 200), &g); err != nil || g.Score != 8.5 {
		t.Fatalf("trakt via sign-in %+v %v", g, err)
	}

	// A non-VIP sign-in: refused once, then hidden, and still signed in.
	signIn("SIGNIN_FREE_FOR_TEST_ONLY")
	rqDo(t, "GET", srv.URL+"/api/v1/metadata/movie/11/reviews?source=trakt&order=helpful", "", 502)
	before := traktCalls
	if n := sources(); n != 1 {
		t.Fatalf("non-VIP: %d sources, want the Trakt tab hidden", n)
	}
	rqDo(t, "GET", srv.URL+"/api/v1/metadata/movie/11/reviews?source=trakt&order=helpful", "", 404)
	if traktCalls != before {
		t.Fatalf("Trakt asked %d more times after it refused the token", traktCalls-before)
	}
	if tok, _ := v.Setting(ctx, metadata.TraktKeyGroup, "trakt_oauth_access"); tok != "SIGNIN_FREE_FOR_TEST_ONLY" {
		t.Fatalf("the sign-in was ended: %q", tok)
	}

	// A new sign-in (VIP again) opens the tab again.
	signIn("SIGNIN_VIP_FOR_TEST_ONLY")
	if n := sources(); n != 2 {
		t.Fatalf("new VIP sign-in: %d sources", n)
	}
}
