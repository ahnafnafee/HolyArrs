package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A conditional read with no read connections available can only succeed
// when the handler recognizes the validator before it lists or enriches titles.
func TestMovieGridConditionalReadSkipsBuilding(t *testing.T) {
	_, store, queue := setup(t)
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	h := routes(a, config{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/library/grid?kind=movie", nil)
	first := httptest.NewRecorder()
	h.ServeHTTP(first, req)
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first GET = %d, ETag %q", first.Code, tag)
	}
	db := store.Read()
	max := db.Stats().MaxOpenConnections
	for range max {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	cached := httptest.NewRecorder()
	req = req.Clone(ctx)
	req.Header.Set("If-None-Match", tag)
	h.ServeHTTP(cached, req)
	if cached.Code != 304 || cached.Body.Len() != 0 || ctx.Err() != nil {
		t.Fatalf("conditional GET = %d, context %v", cached.Code, ctx.Err())
	}
}

func TestMovieGridConditionalReadAfterChange(t *testing.T) {
	srv, store, _ := setup(t)
	get := func(tag string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/library/grid?kind=movie", nil)
		if err != nil {
			t.Fatal(err)
		}
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("ETag")
	}
	_, tag := get("")
	if err := seedCombinedScale(t, store, combinedShape{Movies: 3, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	code, changed := get(tag)
	if code != 200 || changed == tag {
		t.Fatalf("after adding movies: %d %s", code, changed)
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name='New name' WHERE kind='movie'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if code, tag := get(changed); code != 200 || tag == changed {
		t.Fatalf("after renaming movies: %d %s", code, tag)
	}
}

// A write between page selection and enrichment must not mix a new title
// name with the old ordering. The next request must observe that write.
func TestMovieGridSelectionAndEnrichmentShareSnapshot(t *testing.T) {
	_, store, queue := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 2, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx, closeRead, err := store.BeginRead(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead()
	keys, err := mediafiles.MovieGridKeys(ctx, store)
	if err != nil || len(keys) != 2 {
		t.Fatalf("selected %d movies: %v", len(keys), err)
	}
	before := keys[0]
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name='Changed movie' WHERE id=?", before.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	input, err := mediafiles.MoviesByOrderedIDs(ctx, store, []int64{before.ID})
	if err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/library/grid?kind=movie", nil)
	_, rows, err := a.buildTitleRows(req, input, mediafiles.SelectTitleIDs(input), "movie", true)
	if err != nil || len(rows) != 1 || rows[0].Name != before.Name {
		t.Fatalf("enriched rows differ from selected snapshot: projected %q, built %+v: %v", before.Name, rows, err)
	}
	closeRead()
	next, err := mediafiles.MoviesByOrderedIDs(t.Context(), store, []int64{before.ID})
	if err != nil || len(next) != 1 || next[0].Name != "Changed movie" {
		t.Fatalf("fresh rows %+v: %v", next, err)
	}
}

func TestMovieGridSharesOneReadConnection(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 3, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	store.Read().SetMaxOpenConns(1)
	for _, suffix := range []string{"", "&q=movie", "&mode=facets", "&mode=ids", "&group=series"} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/library/grid?kind=movie"+suffix, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-HolyArrs-Language", "es")
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		resp, err := http.DefaultClient.Do(req.WithContext(ctx))
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", suffix, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", suffix, resp.StatusCode)
		}
	}
}

func TestMovieGridInvalidParameterIsJSON(t *testing.T) {
	srv, _, _ := setup(t)
	resp, err := http.Get(srv.URL + "/api/v1/library/grid?kind=movie&sort=unexpected-name")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var reply struct{ Error string }
	if err = json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || reply.Error == "" || strings.Contains(reply.Error, "unexpected-name") {
		t.Fatalf("invalid parameter response: status %d, headers %v, message %q", resp.StatusCode, resp.Header, reply.Error)
	}
}
