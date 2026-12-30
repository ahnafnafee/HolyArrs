package main

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
)

// route: GET /api/v1/titles
// newest=N gives the last movies and shows added that have a picture, past a
// long run of titles without one, and leaves out music and removed titles.
func TestTitlesNewestPosters(t *testing.T) {
	t.Parallel()
	srv, store, _ := setup(t)
	path := srv.URL + "/api/v1/titles?newest="
	type list struct {
		Titles []struct {
			ID      int64
			Kind    string
			Artwork []string
		}
	}
	read := func(n string) (out []string) {
		var got list
		decodeJSON(t, do(t, "GET", path+n, "", 200), &got)
		for _, x := range got.Titles {
			out = append(out, x.Kind+" "+x.Artwork[0])
		}
		return out
	}
	if got := read("16"); len(got) != 0 {
		t.Fatalf("empty Library: %v", got)
	}
	add := func(kind, state, artwork string, n int) {
		t.Helper()
		if err := store.Write(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
				INSERT INTO titles (created_at,created_by,updated_at,updated_by,kind,name,sort_name,overview,aliases,source_ids,metadata_source,keep_up_to_date,new_parts_policy,release_gate,music_types,why_added,artwork,status,state)
				SELECT '2026-01-01T00:00:00Z','{"kind":"system"}','2026-01-01T00:00:00Z','{"kind":"system"}',?,'T','t','','[]','{}','tmdb',1,'all','released','[]','by_hand',?,'released',? FROM n`, n, kind, artwork, state)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	add("movie", "active", `["https://image.tmdb.org/t/p/original/old.jpg"]`, 1)
	add("show", "active", `["poster:abc.jpg","https://image.tmdb.org/t/p/original/wide.jpg"]`, 1)
	add("movie", "active", `[]`, 250)
	add("artist", "active", `["https://image.tmdb.org/t/p/original/artist.jpg"]`, 1)
	add("movie", "removed", `["https://image.tmdb.org/t/p/original/removed.jpg"]`, 1)
	add("movie", "active", `["https://image.tmdb.org/t/p/original/new.jpg"]`, 1)

	const newest, show, old = "movie https://image.tmdb.org/t/p/original/new.jpg", "show /api/v1/artwork/abc.jpg", "movie https://image.tmdb.org/t/p/original/old.jpg"
	if got := read("16"); !slices.Equal(got, []string{newest, show, old}) {
		t.Fatalf("newest: %v", got)
	}
	if got := read("2"); !slices.Equal(got, []string{newest, show}) {
		t.Fatalf("newest=2: %v", got)
	}
	for _, bad := range []string{"", "0", "-1", "51", "x"} {
		do(t, "GET", path+bad, "", 400)
	}
}

// A Kid's posters stay under their age limit, and a part that is off is left out.
func TestTitlesNewestPostersVisibility(t *testing.T) {
	t.Parallel()
	read := func(k *kidRig, who *signedIn) (out []int64) {
		if err := k.st.Write(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE titles SET artwork=json_array('https://image.tmdb.org/t/p/original/'||id||'.jpg')`)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var got struct{ Titles []struct{ ID int64 } }
		decodeJSON(t, who.call("GET", "/api/v1/titles?newest=16", "", 200), &got)
		for _, x := range got.Titles {
			out = append(out, x.ID)
		}
		slices.Sort(out)
		return out
	}
	want := func(k *kidRig, names ...string) (out []int64) {
		for _, n := range names {
			out = append(out, k.ids[n])
		}
		slices.Sort(out)
		return out
	}
	k := newKidRig(t)
	if got, w := read(k, k.kai), want(k, "Gentle Meadow", "Paper Kite", "Harbor Friends"); !slices.Equal(got, w) {
		t.Fatalf("Kid: %v, want %v", got, w)
	}
	if got, w := read(k, k.owner), want(k, "Gentle Meadow", "Paper Kite", "Harbor Friends", "Night Courier", "Iron Verdict", "Quiet Unknown", "Cold Precinct"); !slices.Equal(got, w) {
		t.Fatalf("owner: %v, want %v", got, w)
	}
	k = newKidRig(t, parts.Movies)
	if got, w := read(k, k.owner), want(k, "Harbor Friends", "Cold Precinct"); !slices.Equal(got, w) {
		t.Fatalf("Movies off: %v, want %v", got, w)
	}
}
