package main

import (
	"context"
	"net/http/httptest"
	"time"

	"database/sql"
	"net/http"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Unknown parameters from plugins or older pages are ignored, not refused.
func TestMovieGridIgnoresUnknownParameters(t *testing.T) {
	srv, _, _ := setup(t)
	do(t, "GET", srv.URL+"/api/v1/library/grid?kind=movie&from=plugin&x=1&x=2", "", http.StatusOK)
}

// Queue bookkeeping keeps the kept order, so a later page continues it.
// A library write drops it, so the same continuation is refused.
func TestMovieGridKeepsOrderAcrossQueueWrites(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 5, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var page struct {
		View    string
		Entries []struct{ ID int64 }
	}
	path := srv.URL + "/api/v1/library/grid?kind=movie&limit=2&sort=name"
	decodeJSON(t, do(t, "GET", path, "", 200), &page)
	seen := map[int64]bool{page.Entries[0].ID: true, page.Entries[1].ID: true}
	if err := store.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM jobs WHERE id < 0")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	next := path + "&offset=2&view=" + url.QueryEscape(page.View)
	decodeJSON(t, do(t, "GET", next, "", 200), &page)
	for _, e := range page.Entries {
		if seen[e.ID] {
			t.Fatalf("movie %d repeated on the next page", e.ID)
		}
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name='Aaa first' WHERE id=(SELECT max(id) FROM titles WHERE kind='movie')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	do(t, "GET", next, "", http.StatusConflict)
}

// Other languages get the early 304 too (#2287 did the same for Home): with
// every read connection taken, only an answer that skips building succeeds.
func TestMovieGridEarlyRevalidationInEveryLanguage(t *testing.T) {
	_, store, queue := setup(t)
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	h := routes(a, config{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/library/grid?kind=movie", nil)
	req.Header.Set("X-HolyArrs-Language", "de")
	first := httptest.NewRecorder()
	h.ServeHTTP(first, req)
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first GET = %d, ETag %q", first.Code, tag)
	}
	db := store.Read()
	for range db.Stats().MaxOpenConnections {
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
	if cached.Code != http.StatusNotModified || ctx.Err() != nil {
		t.Fatalf("German conditional GET = %d, context %v", cached.Code, ctx.Err())
	}
}
