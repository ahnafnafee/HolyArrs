package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// route: GET /api/v1/titles/owned
func TestTitlesOwned(t *testing.T) {
	srv, _, _ := lbSetup(t)
	lbDo(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	var got struct {
		Items []mediafiles.OwnedItem `json:"items"`
	}
	if err := json.Unmarshal(lbDo(t, "GET", srv.URL+"/api/v1/titles/owned", "", 200), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].Kind != "movie" || got.Items[0].TMDB != "693134" || got.Items[0].ID == 0 || got.Items[0].State != "wanted" {
		t.Fatalf("owned %+v", got)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/titles/owned", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	tag := resp.Header.Get("ETag")
	if tag == "" || resp.Header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("headers %v", resp.Header)
	}
	req.Header.Set("If-None-Match", tag)
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

// ownedRoute serves GET /api/v1/titles/owned straight from the store for the given caller.
func ownedRoute(t *testing.T, ctx context.Context, st *database.Store, who webserver.Caller, tag string) *httptest.ResponseRecorder {
	t.Helper()
	return ownedRouteParts(t, ctx, st, who, tag, func(string) bool { return true })
}

// ownedRouteParts is ownedRoute with the given part switches.
func ownedRouteParts(t *testing.T, ctx context.Context, st *database.Store, who webserver.Caller, tag string, kindOn func(string) bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/titles/owned", nil).WithContext(webserver.ContextWith(ctx, who))
	if tag != "" {
		req.Header.Set("If-None-Match", tag)
	}
	rec := httptest.NewRecorder()
	m := http.NewServeMux()
	(&mediafiles.OwnedHandlers{Store: st, KidMax: accounts.KidMax, KindOn: kindOn}).Routes(m)
	m.ServeHTTP(rec, req)
	return rec
}

// With every read connection taken, a revalidation of an unchanged list can
// only answer when the handler knows the validator before it runs the query.
func TestTitlesOwnedConditionalReadSkipsQuery(t *testing.T) {
	srv, st, _ := lbSetup(t)
	lbDo(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	who := webserver.Caller{UserID: 1, Perms: []webserver.Perm{webserver.PermApprove}}
	first := ownedRoute(t, t.Context(), st, who, "")
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first GET = %d, ETag %q", first.Code, tag)
	}
	db := st.Read()
	for range db.Stats().MaxOpenConnections {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	rec := ownedRoute(t, ctx, st, who, tag)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || ctx.Err() != nil {
		t.Fatalf("conditional GET = %d, context %v", rec.Code, ctx.Err())
	}
}

// A Library change answers the old validator with the new list.
func TestTitlesOwnedConditionalReadAfterChange(t *testing.T) {
	srv, st, _ := lbSetup(t)
	lbDo(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	approver := webserver.Caller{UserID: 1, Perms: []webserver.Perm{webserver.PermApprove}}
	first := ownedRoute(t, t.Context(), st, approver, "")
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first GET = %d, ETag %q", first.Code, tag)
	}
	if err := st.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET state = 'removed'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rec := ownedRoute(t, t.Context(), st, approver, tag)
	var got struct {
		Items []mediafiles.OwnedItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || len(got.Items) != 0 {
		t.Fatalf("after removing: %d %+v", rec.Code, got)
	}
	tag = rec.Header().Get("ETag")
	if rec := ownedRoute(t, t.Context(), st, approver, tag); rec.Code != http.StatusNotModified {
		t.Fatalf("unchanged again = %d", rec.Code)
	}
}

// The SQL prefilter never drops a row foldMatch keeps.
func TestFoldPrefilterKeepsMatches(t *testing.T) {
	_, st, _ := lbSetup(t)
	db := st.Read()
	for _, c := range []struct {
		name, q string
	}{{"Amélie", "amel"}, {"The Dark Knight", "dark kni"}, {"Ünïcode Song", "unicode"}, {"AC/DC Live", "ac dc"}} {
		words := mediafiles.FoldWords(c.q)
		pre, args := mediafiles.FoldPrefilter("n", words)
		var n int
		if err := db.QueryRow("SELECT count(*) FROM (SELECT ? AS n) WHERE 1 = 1"+pre, append([]any{c.name}, args...)...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if mediafiles.FoldMatch(c.name, words) != (n == 1) {
			t.Fatalf("%q %q: sql %d", c.name, c.q, n)
		}
	}
}

// Kept outside answers survive a restart (they live in SQLite).
func TestKeptOnDisk(t *testing.T) {
	_, st, _ := lbSetup(t)
	_ = buildHandlers(services{Store: st, Version: "test"})
	metadata.KeepOnDisk(context.Background(), st, "extras|movie:1", metadata.TitleExtras{Logo: "x", Scores: []metadata.OutsideScore{}})
	_ = buildHandlers(services{Store: st, Version: "test"})
	k, ok := metadata.LoadKept[metadata.TitleExtras](context.Background(), st, "extras|movie:1")
	if !ok || k.V.Logo != "x" || time.Since(k.At) > time.Minute {
		t.Fatalf("%+v %v", k, ok)
	}
}

// A member sees "requested" only for their own asks (as titleAsks).
func TestTitlesOwnedAsksArePerPerson(t *testing.T) {
	r := lbNewAskRig(t)
	a := lbAskOf(t, r.ana.call("POST", "/api/v1/asks", `{"id":"tmdb:693134"}`, 201))
	r.owner.call("POST", "/api/v1/asks/"+lbItoa(a.ID)+"/approve", `{}`, 200)
	// Members cannot read the Library; a viewer without the right to approve can.
	state := func(who webserver.Caller) string {
		req := httptest.NewRequest("GET", "/api/v1/titles/owned", nil)
		req = req.WithContext(webserver.ContextWith(req.Context(), who))
		rec := httptest.NewRecorder()
		m := http.NewServeMux()
		(&mediafiles.OwnedHandlers{Store: r.st, KidMax: accounts.KidMax, KindOn: func(string) bool { return true }}).Routes(m)
		m.ServeHTTP(rec, req)
		var got struct {
			Items []mediafiles.OwnedItem `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		for _, it := range got.Items {
			if it.TMDB == "693134" {
				return it.State
			}
		}
		return "missing"
	}
	if s := state(webserver.Caller{UserID: r.ana.id}); s != "requested" {
		t.Fatalf("ana %s", s)
	}
	if s := state(webserver.Caller{UserID: r.bo.id}); s != "wanted" {
		t.Fatalf("bo %s", s)
	}
	approver := webserver.Caller{UserID: r.bo.id, Perms: []webserver.Perm{webserver.PermApprove}}
	if s := state(approver); s != "requested" {
		t.Fatalf("approver %s", s)
	}
	// One person's validator never stands for another's list: not across
	// whose asks count, a Kid limit, hidden parts or the part switches.
	tag := ownedRoute(t, t.Context(), r.st, approver, "").Header().Get("ETag")
	if rec := ownedRoute(t, t.Context(), r.st, approver, tag); rec.Code != http.StatusNotModified {
		t.Fatalf("approver again = %d", rec.Code)
	}
	approve := []webserver.Perm{webserver.PermApprove}
	for _, who := range []webserver.Caller{
		{UserID: r.bo.id},
		{UserID: r.bo.id, Role: webserver.RoleMember, MaxRating: "G", Perms: approve},
		{UserID: r.bo.id, Role: webserver.RoleMember, HiddenParts: []string{"movies"}, Perms: approve},
	} {
		if rec := ownedRoute(t, t.Context(), r.st, who, tag); rec.Code != 200 {
			t.Fatalf("%+v with the approver's validator = %d", who, rec.Code)
		}
	}
	moviesOff := func(kind string) bool { return kind != "movie" }
	if rec := ownedRouteParts(t, t.Context(), r.st, approver, tag, moviesOff); rec.Code != 200 {
		t.Fatalf("Movies off with the approver's validator = %d", rec.Code)
	}
	// Two people without the right to approve each see only their own asks.
	ana := webserver.Caller{UserID: r.ana.id}
	anaTag := ownedRoute(t, t.Context(), r.st, ana, "").Header().Get("ETag")
	rec := ownedRoute(t, t.Context(), r.st, webserver.Caller{UserID: r.bo.id}, anaTag)
	if rec.Code != 200 {
		t.Fatalf("bo with ana's validator = %d", rec.Code)
	}
	var got struct {
		Items []mediafiles.OwnedItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].State != "wanted" {
		t.Fatalf("bo with ana's validator: %+v", got)
	}
}

// The wiki copy on disk is keyed without the caller's name, and each kind
// of kept answer is capped.
func TestKeptKeysBounded(t *testing.T) {
	_, st, _ := lbSetup(t)
	old := metadata.KeptPerPrefix
	metadata.KeptPerPrefix = 40
	t.Cleanup(func() { metadata.KeptPerPrefix = old })
	_ = buildHandlers(services{Store: st, Version: "test"})
	ctx := context.Background()
	for i := range metadata.KeptPerPrefix + 5 {
		metadata.KeepOnDisk(ctx, st, "extras|movie:"+lbItoa(int64(i+1)), metadata.TitleExtras{Scores: []metadata.OutsideScore{}})
	}
	if err := (metadata.LookupCache{Store: st}).TrimKind(ctx, "extras", metadata.KeptPerPrefix); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.Read().QueryRow("SELECT count(*) FROM lookup_cache WHERE key LIKE 'extras|%'").Scan(&n); err != nil || n != metadata.KeptPerPrefix {
		t.Fatalf("kept %d %v", n, err)
	}
}

// A bogus name cannot change what another caller gets for a person.
func TestWikiNameCannotPoison(t *testing.T) {
	_, st, _ := lbSetup(t)
	a := buildHandlers(services{Store: st, Version: "test", WikiPerson: func(_ context.Context, id, name string) (metadata.WikiEntity, error) {
		return metadata.WikiEntity{Born: "by " + name}, nil
	}})
	get := func(q string) metadata.WikiFacts {
		req := httptest.NewRequest("GET", "/api/v1/wiki/person/5"+q, nil)
		req.SetPathValue("kind", "person")
		req.SetPathValue("id", "5")
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, req)
		var v metadata.WikiFacts
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return v
	}
	if v := get("?name=Bogus"); v.Born != "by Bogus" {
		t.Fatalf("named %+v", v)
	}
	if v := get(""); v.Born != "by " {
		t.Fatalf("shared answer poisoned: %+v", v)
	}
	// A fresh process reads the disk copy: still the name-free one.
	_ = buildHandlers(services{Store: st, Version: "test"})
	if k, ok := metadata.LoadKept[metadata.WikiFacts](context.Background(), st, "wiki|person:5"); !ok || k.V.Born != "by " {
		t.Fatalf("disk %+v %v", k, ok)
	}
}
