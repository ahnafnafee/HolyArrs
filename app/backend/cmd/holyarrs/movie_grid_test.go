package main

import (
	"database/sql"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"testing"
)

func TestMovieGridFirstPage(t *testing.T) {
	srv, store, _ := setup(t)
	shape := combinedShape{Movies: 97, Shows: 1, EpisodesPerShow: 2, Feeds: 1}
	if err := seedCombinedScale(t, store, shape, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var page struct {
		View          string
		Entries       []struct{ ID int64 }
		MatchedTitles int `json:"matched_titles"`
	}
	path := srv.URL + "/api/v1/library/grid?kind=movie"
	decodeJSON(t, do(t, "GET", path, "", 200), &page)
	if len(page.Entries) != 96 || page.MatchedTitles != shape.Movies {
		t.Fatalf("first page has %d entries, %d matching titles", len(page.Entries), page.MatchedTitles)
	}

	if page.View == "" {
		t.Fatal("missing continuation token")
	}
	last := page.Entries[95].ID
	next := path + "&offset=96&view=" + url.QueryEscape(page.View)
	decodeJSON(t, do(t, "GET", next, "", 200), &page)
	if len(page.Entries) != 1 || page.Entries[0].ID == last {
		t.Fatalf("unexpected final page: %+v", page.Entries)
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET state='removed' WHERE id=?", last)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	do(t, "GET", next, "", 409)
	for _, arg := range []string{"limit=101", "offset=-1", "sort=bogus"} {
		do(t, "GET", path+"&"+arg, "", 400)
	}
	r, err := http.Get(path)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	req, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("If-None-Match", r.Header.Get("ETag"))
	cached, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer cached.Body.Close()
	if cached.StatusCode != 304 {
		t.Fatalf("revalidation returned %d", cached.StatusCode)
	}
}

func TestMovieGridSearchBeyondFirstPage(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 99, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET name='Zoological',aliases='["Menagerie"]' WHERE name='Fixture Movie 0098'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"ologi", "menag"} {
		var page struct {
			Entries []struct{ Name string }
			Matched int `json:"matched_titles"`
			Total   int `json:"kind_total"`
		}
		decodeJSON(t, do(t, "GET", srv.URL+"/api/v1/library/grid?kind=movie&q="+q, "", 200), &page)
		if page.Matched != 1 || page.Total != 99 || len(page.Entries) != 1 || page.Entries[0].Name != "Zoological" {
			t.Fatalf("query %q: %+v", q, page)
		}
	}
}

// route: GET /api/v1/library/grid
func TestMovieGridCountsOnlyVisibleTitles(t *testing.T) {
	k := newKidRig(t)
	k.hideFor(t, "movies")
	for _, person := range []*signedIn{k.owner, k.ana, k.kai} {
		var legacy struct{ Titles []struct{ ID int64 } }
		decodeJSON(t, person.call("GET", "/api/v1/titles?grid=1&kind=movie", "", 200), &legacy)
		var page struct {
			Entries []struct{ ID int64 }
			Total   int `json:"kind_total"`
			Matched int `json:"matched_titles"`
		}
		decodeJSON(t, person.call("GET", "/api/v1/library/grid?kind=movie", "", 200), &page)
		if page.Total != len(legacy.Titles) || page.Matched != page.Total || len(page.Entries) != page.Total {
			t.Fatalf("viewer %d got %d/%d and %d entries; expected %d", person.id, page.Matched, page.Total, len(page.Entries), len(legacy.Titles))
		}
		allowed := make(map[int64]bool, len(legacy.Titles))
		for _, t := range legacy.Titles {
			allowed[t.ID] = true
		}
		for _, entry := range page.Entries {
			if !allowed[entry.ID] {
				t.Fatalf("unexpected movie %d for viewer %d", entry.ID, person.id)
			}
			delete(allowed, entry.ID)
		}
	}
}

func TestMovieGridResolutionRange(t *testing.T) {
	srv, _, _ := setup(t)
	path := srv.URL + "/api/v1/library/grid?kind=movie&resolution="
	do(t, "GET", path+strconv.Itoa(math.MaxInt), "", http.StatusOK)
	do(t, "GET", path+strconv.FormatUint(uint64(math.MaxInt)+1, 10), "", http.StatusBadRequest)
}
