package main

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestMovieGridScale measures the full Movies request on the same data as the
// paged request. Keep fixture creation and offline gzip sizing outside timing.
func TestMovieGridScale(t *testing.T) {
	if os.Getenv("HOLYARRS_MOVIE_GRID_SCALE") != "1" {
		t.Skip("set HOLYARRS_MOVIE_GRID_SCALE=1 to run the large Movies fixture")
	}
	const movies = 42223
	srv, store, _ := setup(t)
	shape := combinedShape{Movies: movies, Shows: 1, EpisodesPerShow: 2, Feeds: 1}
	if err := seedCombinedScale(t, store, shape, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	// A shared alias exercises the existing ID-bounded enrichment path against
	// exactly one page of movies while the rest of the library is present.
	err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET aliases = '["gridbenchmark"]'
			WHERE id IN (SELECT id FROM titles WHERE kind = 'movie' ORDER BY id LIMIT 96)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		path  string
		count int
	}{
		{"full", "/api/v1/titles?grid=1&kind=movie", movies},
		{"indexed-search-control", "/api/v1/titles?grid=1&kind=movie&q=gridbenchmark", 96},
		{"first-page", "/api/v1/library/grid?kind=movie", 96},
		{"deep-page", "/api/v1/library/grid?kind=movie&offset=30000", 96},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for run := 1; run <= 3; run++ {
				started := time.Now()
				body := do(t, "GET", srv.URL+tc.path, "", 200)
				elapsed := time.Since(started)
				var result struct {
					Titles  []struct{ ID int64 }
					Entries []struct{ ID int64 }
				}
				if err := json.Unmarshal(body, &result); err != nil {
					t.Fatal(err)
				}
				if got := len(result.Titles) + len(result.Entries); got != tc.count {
					t.Fatalf("full grid returned %d movies, want %d", got, tc.count)
				}
				var compressed bytes.Buffer
				w := gzip.NewWriter(&compressed)
				if _, err := w.Write(body); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				t.Logf("run %d: GET %v, %d titles, %d decoded bytes, %d gzip bytes", run, elapsed, tc.count, len(body), compressed.Len())
			}
		})
	}
	t.Run("filter counts", func(t *testing.T) {
		for run := 1; run <= 3; run++ {
			start := time.Now()
			body := do(t, "GET", srv.URL+"/api/v1/library/grid?kind=movie&mode=facets", "", http.StatusOK)
			elapsed := time.Since(start)
			var facets struct{ Counts json.RawMessage }
			decodeJSON(t, body, &facets)
			if len(facets.Counts) == 0 {
				t.Fatal("filter counts missing")
			}
			t.Logf("run %d: GET %v, %d decoded bytes", run, elapsed, len(body))
		}
	})
	t.Run("conditional page", func(t *testing.T) {
		path := srv.URL + "/api/v1/library/grid?kind=movie"
		resp, err := http.Get(path)
		if err != nil {
			t.Fatal(err)
		}
		tag := resp.Header.Get("ETag")
		_, err = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if err != nil || tag == "" {
			t.Fatalf("page validator missing or unreadable: %v", err)
		}
		check := func(label string) {
			req, err := http.NewRequest("GET", path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("If-None-Match", tag)
			start := time.Now()
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if r.StatusCode != http.StatusNotModified {
				t.Fatalf("%s: %d", label, r.StatusCode)
			}
			t.Logf("%s: HTTP 304, %v", label, time.Since(start))
		}
		check("immediate")
		err = store.Write(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE sources SET name=name||' changed' WHERE id=(SELECT min(id) FROM sources)")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		check("after an unrelated write")
	})
}
