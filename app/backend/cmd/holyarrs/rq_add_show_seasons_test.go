package main

import (
	"encoding/json"
	"slices"
	"testing"
)

// TestAddShowPickedSeasons: season_numbers keeps exactly those seasons up to
// date, Specials stay off unless picked, and a bad number is refused.
func TestAddShowPickedSeasons(t *testing.T) {
	t.Parallel()
	srv, st := rqShowSetup(t)
	rqDo(t, "POST", srv.URL+"/api/v1/shows", `{"id":"tmdb:100","season_numbers":[-1]}`, 400)
	var a rqAddAnswer
	_ = json.Unmarshal(rqDo(t, "POST", srv.URL+"/api/v1/shows", `{"id":"tmdb:100","season_numbers":[2]}`, 201), &a)
	rows, err := st.Read().Query("SELECT number, keep_up_to_date FROM parts WHERE title_id = ? AND kind = 'season' ORDER BY number", a.Title.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var kept, all []int
	for rows.Next() {
		var n int
		var k bool
		if err := rows.Scan(&n, &k); err != nil {
			t.Fatal(err)
		}
		all = append(all, n)
		if k {
			kept = append(kept, n)
		}
	}
	if len(all) < 2 || !slices.Equal(kept, []int{2}) {
		t.Fatalf("seasons %v kept %v, want only 2", all, kept)
	}
}
