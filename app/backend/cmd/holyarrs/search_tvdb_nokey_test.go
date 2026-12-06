package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// A reported case: the show details default is TVDB (as an import
// from the older apps sets it) but no TVDB key is saved. Search then found
// no shows at all: "Strike 2017", "tmdb:72748" and "tvdb:319742" showed only
// movies or nothing, and adding a show with no source named failed. Search
// and adding use TMDB while TVDB has no key.

// route: GET /api/v1/shows/lookup
// route: GET /api/v1/search/suggest
func TestSearchFindsShowsWithKeylessTVDBDefault(t *testing.T) {
	t.Parallel()
	r := strikeRig(t)
	// TVDB with no key, as the app wires it (showSources).
	r.asks.Library.Shows["tvdb"] = metadata.TVDBOrTMDB{TVDB: &metadata.TVDB{}, TMDB: r.asks.Library.Shows["tmdb"]}
	r.owner.call("PUT", "/api/v1/settings/shows", `{"season_choice":"all","new_seasons":"all","episode_order":"aired","details_source":"tvdb","keep_specials":false,"episode_wait_minutes":0}`, 200)
	for _, term := range []string{"Strike+2017", "tmdb:72748", "tvdb:319742"} {
		var look struct {
			Shows []showResult `json:"shows"`
		}
		_ = json.Unmarshal(r.owner.call("GET", "/api/v1/shows/lookup?term="+term, "", 200), &look)
		if len(look.Shows) == 0 || look.Shows[0].Name != "Strike" {
			t.Errorf("show lookup %s: %+v", term, look.Shows)
		}
		got := suggestOf(t, r.owner.call("GET", "/api/v1/search/suggest?q="+term+"&kind=all", "", 200))
		if !hasRow(got, "show", "Strike", "72748") {
			t.Errorf("suggest %s: %+v", term, got.Items)
		}
	}
	// A show TMDB does not know is not found, as with a TMDB default.
	var none struct {
		Shows []showResult `json:"shows"`
	}
	_ = json.Unmarshal(r.owner.call("GET", "/api/v1/shows/lookup?term=tvdb:1&source=tvdb", "", 200), &none)
	if len(none.Shows) != 0 {
		t.Errorf("tvdb:1: %+v", none.Shows)
	}
	// Adding, with TVDB named or no source named (requests, lists, imports
	// and the older apps' API), takes TMDB and keeps it for refreshes.
	var added struct {
		Title struct {
			Name string `json:"name"`
			Show struct {
				DetailsSource string `json:"details_source"`
			} `json:"show"`
		} `json:"title"`
	}
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/shows", `{"id":"tvdb:319742","details_source":"tvdb"}`, 201), &added)
	if added.Title.Name != "Strike" || added.Title.Show.DetailsSource != "tmdb" {
		t.Errorf("added: %+v", added.Title)
	}
}

// Seerr and Overseerr look a show up through the older apps' API: with a
// TVDB default and no key it finds the show too.
func TestOldAppLookupWithKeylessTVDBDefault(t *testing.T) {
	t.Parallel()
	f := newOldAppFix(t)
	f.turnOn()
	f.lib.Shows["tvdb"] = metadata.TVDBOrTMDB{TVDB: f.lib.Shows["tvdb"], TMDB: f.lib.Shows["tmdb"]}
	if st, body := f.session("PUT", "/api/v1/settings/shows", `{"season_choice":"all","new_seasons":"all","episode_order":"aired","details_source":"tvdb","keep_specials":false,"episode_wait_minutes":0}`); st != 200 {
		t.Fatalf("settings: %d %s", st, body)
	}
	arrList(t, "lookup", f.arrOK(f.sonarrKey, "GET", "/sonarr/api/v3/series/lookup?term=tvdb:200", "", 200), 1)
	arrList(t, "free text lookup", f.arrOK(f.sonarrKey, "GET", "/sonarr/api/v3/series/lookup?term=lab", "", 200), 1)
}

// The app wires TVDB with TMDB behind it.
func TestShowSourcesTVDBFallsBackToTMDB(t *testing.T) {
	h, err := metadata.NewHosted(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := showSources(nil, h)["tvdb"].(metadata.TVDBOrTMDB); !ok {
		t.Fatal("tvdb is not wired as TVDBOrTMDB")
	}
}

// With a TVDB default and no key, a TVDB id TMDB has no link for is still
// found through TVMaze, and a show kept on TVDB is not refreshed from TMDB.
func TestKeylessTVDBOtherIDsAndRefresh(t *testing.T) {
	t.Parallel()
	r := strikeRig(t)
	lib := r.asks.Library
	lib.Shows["tvmaze"] = &fakeShowSource{shows: map[string]metadata.Show{"tvdb:777": {Source: "tvmaze", Name: "Quiet Pier", Year: 2019,
		IDs: map[string]string{"tvdb": "777", "tvmaze": "5"}}}}
	lib.Shows["tvdb"] = metadata.TVDBOrTMDB{TVDB: &metadata.TVDB{}, TMDB: lib.Shows["tmdb"]}
	r.owner.call("PUT", "/api/v1/settings/shows", `{"season_choice":"all","new_seasons":"all","episode_order":"aired","details_source":"tvdb","keep_specials":false,"episode_wait_minutes":0}`, 200)
	var added struct {
		Title struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Show struct {
				DetailsSource string `json:"details_source"`
			} `json:"show"`
		} `json:"title"`
	}
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/shows", `{"id":"tvdb:777"}`, 201), &added)
	if added.Title.Name != "Quiet Pier" || added.Title.Show.DetailsSource != "tvmaze" {
		t.Fatalf("tvdb:777 added: %+v", added.Title)
	}
	// A show kept on TVDB (its key since removed) keeps its seasons.
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/shows", `{"id":"tmdb:72748"}`, 201), &added)
	ctx := context.Background()
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET metadata_source = 'tvdb' WHERE id = ?", added.Title.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := shows.New(lib).RefreshShow(ctx, added.Title.ID, domain.System, nil); !errors.Is(err, metadata.ErrNoTVDBKey) {
		t.Fatalf("refresh: %v, want the no-key error", err)
	}
	var src string
	if err := r.st.Read().QueryRowContext(ctx, "SELECT metadata_source FROM titles WHERE id = ?", added.Title.ID).Scan(&src); err != nil || src != "tvdb" {
		t.Fatalf("source %q, %v", src, err)
	}
}
