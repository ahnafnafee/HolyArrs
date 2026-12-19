package main

import (
	"database/sql"
	"net/url"
	"slices"
	"testing"
)

func TestMovieGridGroupsSelectionsAndFacets(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 7, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO movie_collections(id,source_id,name) VALUES(1,'tmdb:1','One');
  INSERT INTO movie_collection_titles(collection_id,title_id) SELECT 1,id FROM titles WHERE kind='movie' AND name<'Fixture Movie 0004';
  UPDATE titles SET keep_up_to_date=0 WHERE name IN ('Fixture Movie 0006','Fixture Movie 0002');
  UPDATE titles SET year=NULL WHERE name='Fixture Movie 0000'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	path := srv.URL + "/api/v1/library/grid?kind=movie"
	type entry struct {
		Type  string
		ID    int64
		Name  string
		Count int
	}
	type result struct {
		Entries          []entry
		Offset, Position int
		EntryTotal       int `json:"entry_total"`
		Matched          int `json:"matched_titles"`
		Total            int `json:"kind_total"`
		View             string
		Letters          map[string]int64
		IDs              []int64
		Selection        []movieSelection
		Counts           movieFacetCounts
		Missing          int `json:"missing_count"`
		Better           int `json:"better_count"`
	}
	read := func(query string) result {
		t.Helper()
		var out result
		decodeJSON(t, do(t, "GET", path+query, "", 200), &out)
		return out
	}
	first := read("&group=series&sort=name&limit=2")
	if first.EntryTotal != 9 || first.Total != 7 || first.Matched != 7 || len(first.Entries) != 2 || first.Entries[0].Type != "head" || first.Entries[0].Count != 4 || first.Entries[0].Name != "One" || first.Entries[1].Name != "Fixture Movie 0000" {
		t.Fatalf("grouped first %+v", first)
	}
	second := read("&group=series&sort=name&limit=2&offset=2&view=" + url.QueryEscape(first.View))
	if len(second.Entries) != 2 || second.Entries[0].Name != "Fixture Movie 0001" || second.Entries[1].Name != "Fixture Movie 0002" {
		t.Fatalf("group continuation %+v", second)
	}
	only := read("&group=series&missing=only")
	if only.EntryTotal != 1 || len(only.Entries) != 1 || only.Entries[0].Type != "head" {
		t.Fatalf("missing-only groups %+v", only)
	}
	if got := read("&group=series&missing=only&complete=1"); got.EntryTotal != 0 {
		t.Fatalf("complete group in missing-only view: %+v", got)
	}
	page := read("&sort=name&dir=desc&limit=2")
	if page.Entries[0].Name != "Fixture Movie 0006" || page.Letters["F"] != first.Entries[1].ID {
		t.Fatalf("descending name order %+v", page)
	}
	// Same title lies at index 6 in ascending order. The requested letter jump is also addressable without fetching earlier pages.
	p := read("&sort=name&limit=2&locate=" + itoa(page.Entries[0].ID))
	if p.Position != 6 || p.Offset != 6 || len(p.Entries) != 1 || p.Entries[0].ID != page.Entries[0].ID {
		t.Fatalf("locate %+v", p)
	}
	if p := read("&sort=name&letter=F&limit=2"); p.Position != 0 || p.Entries[0].Name != "Fixture Movie 0000" {
		t.Fatalf("letter %+v", p)
	}
	for _, dir := range []string{"asc", "desc"} {
		p := read("&sort=year&dir=" + dir)
		if p.Entries[6].Name != "Fixture Movie 0000" {
			t.Fatalf("null year in %s order: %+v", dir, p)
		}
	}
	later := read("&kept=later&mode=ids")
	if len(later.Selection) != 1 || later.Selection[0].Name != "Fixture Movie 0006" || !later.Selection[0].Later || len(later.IDs) != 1 || later.IDs[0] != later.Selection[0].ID {
		t.Fatalf("selection %+v", later)
	}
	c := read("&mode=facets&show=have&kept=off")
	if c.Counts.Status["all"] != 2 || c.Counts.Status["have"] != 1 || c.Counts.Status["missing"] != 1 || c.Counts.Kept["off"] != 1 || c.Counts.Kept["any"] != 5 || c.Missing != 2 || c.Better != 0 {
		t.Fatalf("cross-filter counts %+v", c)
	}
	for _, key := range movieGridValues["sort"] {
		p := read("&sort=" + key)
		if len(p.Entries) != 7 {
			t.Fatalf("sort %s lost an entry", key)
		}
	}
}

func TestMovieGridSelectionAndFacetAccess(t *testing.T) {
	k := newKidRig(t)
	k.hideFor(t, "movies")
	path := "/api/v1/library/grid?kind=movie"
	var hidden struct {
		Counts  movieFacetCounts
		Matched int `json:"matched_titles"`
	}
	decodeJSON(t, k.ana.call("GET", path+"&mode=facets", "", 200), &hidden)
	if hidden.Matched != 0 || hidden.Counts.Status["all"] != 0 || len(hidden.Counts.Folders) != 0 {
		t.Fatalf("hidden movie options %+v", hidden)
	}
	k.kai.call("GET", path+"&mode=ids", "", 403)
	var allowed struct {
		Entries []struct{ Name string }
		Matched int `json:"matched_titles"`
	}
	decodeJSON(t, k.kai.call("GET", path+"&sort=rules&folder=1", "", 200), &allowed)
	var names []string
	for _, e := range allowed.Entries {
		names = append(names, e.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Gentle Meadow", "Paper Kite"}) {
		t.Fatalf("limited view %+v", allowed)
	}
}

func TestMovieGridStatusSortAcrossFolders(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 4, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	// A movie that's present in its first folder has a failed second version.
	// Global status uses its strongest slot, while a folder only sees its own slots.
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO versions (created_at,created_by,updated_at,updated_by,title_id,label,pick_rules_id,library_folder_id,folder_name,keep_up_to_date,is_main)
		 SELECT v.created_at,v.created_by,v.updated_at,v.updated_by,v.title_id,'Second version',v.pick_rules_id,
		 (SELECT id FROM library_folders WHERE kind='movie' AND id!=v.library_folder_id LIMIT 1),v.folder_name,1,0
		 FROM versions v JOIN titles t ON t.id=v.title_id WHERE t.name='Fixture Movie 0002';
		 INSERT INTO slots (created_at,created_by,updated_at,updated_by,item_id,version_id,state)
		 SELECT i.created_at,i.created_by,i.updated_at,i.updated_by,i.id,v.id,'failed' FROM versions v JOIN items i ON i.title_id=v.title_id WHERE v.label='Second version';
		 UPDATE slots SET state='better_wanted' WHERE item_id IN (SELECT i.id FROM items i JOIN titles t ON t.id=i.title_id WHERE t.name='Fixture Movie 0000');
		 UPDATE slots SET state='not_out_yet' WHERE item_id IN (SELECT i.id FROM items i JOIN titles t ON t.id=i.title_id WHERE t.name='Fixture Movie 0003')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	path := srv.URL + "/api/v1/library/grid?kind=movie"
	var p struct{ Entries []struct{ Name string } }
	decodeJSON(t, do(t, "GET", path+"&sort=status&dir=asc", "", 200), &p)
	var got []string
	for _, e := range p.Entries {
		got = append(got, e.Name)
	}
	if !slices.Equal(got, []string{"Fixture Movie 0002", "Fixture Movie 0000", "Fixture Movie 0003", "Fixture Movie 0001"}) {
		t.Fatalf("status order %v", got)
	}
	var primary, secondary int64
	if err := store.Read().QueryRow("SELECT v.library_folder_id FROM versions v WHERE label='Second version'").Scan(&secondary); err != nil {
		t.Fatal(err)
	}
	if err := store.Read().QueryRow("SELECT library_folder_id FROM versions WHERE title_id=(SELECT id FROM titles WHERE name='Fixture Movie 0002') AND is_main=1").Scan(&primary); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		folder        int64
		missing, have int
	}{{primary, 0, 3}, {secondary, 1, 0}} {
		var f struct {
			Counts  movieFacetCounts
			Missing int `json:"missing_count"`
		}
		decodeJSON(t, do(t, "GET", path+"&mode=facets&show=have&folder="+itoa(tc.folder), "", 200), &f)
		if f.Counts.Status["missing"] != tc.missing || f.Counts.Status["have"] != tc.have || f.Missing != tc.missing || f.Counts.Folders[primary] != 3 || f.Counts.Folders[secondary] != 0 {
			t.Fatalf("folder %d: %+v", tc.folder, f)
		}
	}
	do(t, "GET", path+"&codec=unknown-format", "", 400)
}
