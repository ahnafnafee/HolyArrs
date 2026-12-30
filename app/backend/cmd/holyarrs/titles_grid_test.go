package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// route: GET /api/v1/titles
// The Library grid list carries every title of the full list, in the same
// order, with everything the Library page draws, sorts and filters by, and
// leaves out what only a title's own page reads.
func TestTitlesGridKeepsWhatTheLibraryReads(t *testing.T) {
	t.Parallel()
	t.Run("movie with a file", func(t *testing.T) {
		t.Parallel()
		srv, s, _ := setup(t)
		var add struct {
			Title TitleView `json:"title"`
		}
		_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201), &add)
		err := s.Write(context.Background(), func(tx *sql.Tx) error {
			name := "Movie.mkv"
			slot := add.Title.Slots[0]
			id, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{slot.ID}, VersionID: slot.VersionID, RelativePath: name, Size: 4 << 30, AddedAt: time.Now().UTC(),
				Languages: []string{"en"}, MediaInfo: map[string]any{"runtime_seconds": 5160, "container": "matroska"}, ReleaseName: &name, Quality: mediafiles.Quality{Resolution: 1080, Source: "bluray", Codec: "x265"}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}, domain.System)
			if err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE titles SET runtime_minutes = 167 WHERE id = ?", add.Title.ID); err != nil {
				return err
			}
			_, err = tx.Exec("UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", id, slot.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		checkGrid(t, srv, 1)
		// An 86 min file on a feature-length movie is marked, in both lists (#1968).
		var got struct {
			Titles []TitleView `json:"titles"`
		}
		_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/titles?grid=1", "", 200), &got)
		if len(got.Titles) != 1 || got.Titles[0].RuntimeMinutes < 100 || got.Titles[0].Slots[0].LengthOff == "" {
			t.Fatalf("grid: want the 86 min file marked, got %+v", got.Titles)
		}
	})
	t.Run("show with seasons", func(t *testing.T) {
		t.Parallel()
		srv, s, _, _ := showSetup(t)
		var add struct {
			Title TitleView `json:"title"`
		}
		_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/shows", `{"id":"tmdb:100","more_versions":[{"label":"4K"}]}`, 201), &add)
		err := s.Write(context.Background(), func(tx *sql.Tx) error {
			for i, res := range []int{1080, 2160, 1080} {
				name := fmt.Sprintf("Show.S01E0%d.mkv", i+1)
				fid, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: add.Title.Versions[i%2].ID, RelativePath: name, Size: 1 << 30, AddedAt: time.Now().UTC(),
					Languages: []string{"en"}, MediaInfo: map[string]any{}, ReleaseName: &name, Quality: mediafiles.Quality{Resolution: res}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}, domain.System)
				if err != nil {
					return err
				}
				// Each file sits in an episode Slot of its Version (#2358).
				if _, err = tx.Exec(`UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = (SELECT min(id) FROM slots WHERE version_id = ? AND file_id IS NULL)`, fid, add.Title.Versions[i%2].ID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		checkGrid(t, srv, 1)
		// The grid says in how many Versions the show has files, for "More than one copy" (#2358).
		var got struct {
			Titles []TitleView `json:"titles"`
		}
		var copies struct {
			Titles []struct {
				FileVersions int `json:"file_versions"`
			} `json:"titles"`
		}
		_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/titles?grid=1", "", 200), &copies)
		if got := copies.Titles[0].FileVersions; got != 2 {
			t.Fatalf("grid file_versions = %d; want 2", got)
		}
		// The grid carries the show's episode file resolutions for the Resolution filter; the full list does not.
		var grid, full struct {
			Titles []struct {
				Resolutions []int `json:"resolutions"`
			} `json:"titles"`
		}
		_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/titles?grid=1", "", 200), &grid)
		_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/titles", "", 200), &full)
		if got := fmt.Sprint(grid.Titles[0].Resolutions); got != "[1080 2160]" {
			t.Fatalf("grid resolutions = %s; want [1080 2160]", got)
		}
		if full.Titles[0].Resolutions != nil {
			t.Fatalf("full list carries resolutions %v", full.Titles[0].Resolutions)
		}
		// A file the disk check found gone is counted, for the Library's "Missing file".
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = 'missing' WHERE id = (SELECT max(file_id) FROM slots WHERE version_id = ?)", add.Title.Versions[0].ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/titles?grid=1", "", 200), &got)
		if sh := got.Titles[0].Show; sh == nil || sh.FileMissing != 1 {
			t.Fatalf("grid: want one missing file, got %+v", sh)
		}
	})
}

func checkGrid(t *testing.T, srv *httptest.Server, count int) {
	t.Helper()
	rows := func(path string) []map[string]json.RawMessage {
		var w struct {
			Titles []map[string]json.RawMessage `json:"titles"`
		}
		if err := json.Unmarshal(do(t, "GET", srv.URL+path, "", 200), &w); err != nil {
			t.Fatal(err)
		}
		return w.Titles
	}
	full, grid := rows("/api/v1/titles"), rows("/api/v1/titles?grid=1")
	if len(full) != count || len(grid) != len(full) {
		t.Fatalf("full %d titles, grid %d", len(full), len(grid))
	}
	same := []string{"id", "kind", "name", "year", "overview", "ids", "keep_up_to_date", "artwork", "backdrop", "logo", "genres", "runtime_minutes",
		"rating", "score", "votes", "added_at", "size_bytes", "folder_path", "library_folder_id", "pick_rules_id", "pick_rules_name",
		"copy", "last_activity", "cinema_date", "digital_date", "physical_date"}
	omitted := []string{"gate_reason", "gate_open", "gate_opens_at", "gate_delay_days", "gate_driver", "release_gate",
		"why_added", "stage", "tags", "people", "no_downloader", "other_names", "original_language", "refreshed_at", "dropped_at"}
	for i, f := range full {
		g := grid[i]
		for _, k := range same {
			if !bytes.Equal(f[k], g[k]) {
				t.Errorf("title %d key %s: full %s, grid %s", i, k, f[k], g[k])
			}
		}
		for _, k := range omitted {
			if _, ok := g[k]; ok {
				t.Errorf("title %d: grid still carries %s", i, k)
			}
		}
		var fa []json.RawMessage
		_ = json.Unmarshal(f["asks"], &fa)
		if len(fa) == 0 {
			if _, ok := g["asks"]; ok {
				t.Errorf("title %d: grid kept empty asks %s", i, g["asks"])
			}
		}
		var fv, gv []map[string]json.RawMessage
		_ = json.Unmarshal(f["versions"], &fv)
		_ = json.Unmarshal(g["versions"], &gv)
		if len(gv) != len(fv) {
			t.Fatalf("title %d: %d versions in grid, %d in full", i, len(gv), len(fv))
		}
		for j := range fv {
			if !bytes.Equal(fv[j]["library_folder_id"], gv[j]["library_folder_id"]) {
				t.Errorf("title %d version %d: grid folder %s, full folder %s", i, j, gv[j]["library_folder_id"], fv[j]["library_folder_id"])
			}
			if !bytes.Equal(fv[j]["label"], gv[j]["label"]) || len(gv[j]) > 4 {
				t.Errorf("title %d version %d: grid %v, full label %s", i, j, gv[j], fv[j]["label"])
			}
		}
		var fs, gs []map[string]json.RawMessage
		_ = json.Unmarshal(f["slots"], &fs)
		_ = json.Unmarshal(g["slots"], &gs)
		if len(gs) != len(fs) {
			t.Fatalf("title %d: %d slots in grid, %d in full", i, len(gs), len(fs))
		}
		for j := range fs {
			for _, k := range []string{"id", "version_id", "state", "state_label", "reason", "download", "length_off"} {
				if !bytes.Equal(fs[j][k], gs[j][k]) {
					t.Errorf("title %d slot %d key %s: full %s, grid %s", i, j, k, fs[j][k], gs[j][k])
				}
			}
			var fd, gd map[string]json.RawMessage
			_ = json.Unmarshal(fs[j]["download"], &fd)
			_ = json.Unmarshal(gs[j]["download"], &gd)
			if (fd == nil) != (gd == nil) {
				t.Errorf("title %d slot %d download: full %v, grid %v", i, j, fd, gd)
			} else if fd != nil {
				for _, k := range []string{"state", "progress", "active"} {
					if !bytes.Equal(fd[k], gd[k]) {
						t.Errorf("title %d slot %d download %s: full %s, grid %s", i, j, k, fd[k], gd[k])
					}
				}
			}
			var ff, gf map[string]json.RawMessage
			_ = json.Unmarshal(fs[j]["file"], &ff)
			_ = json.Unmarshal(gs[j]["file"], &gf)
			if (ff == nil) != (gf == nil) || !bytes.Equal(ff["State"], gf["State"]) || !bytes.Equal(ff["Quality"], gf["Quality"]) || len(gf) > 3 {
				t.Errorf("title %d slot %d file: grid %v, full state %s", i, j, gf, ff["State"])
			}
		}
		if f["show"] != nil {
			var fshow, gshow map[string]json.RawMessage
			_ = json.Unmarshal(f["show"], &fshow)
			_ = json.Unmarshal(g["show"], &gshow)
			showKeep := []string{"issues", "episode_order", "status", "network", "episodes", "missing", "not_out_yet",
				"in_library", "better_wanted", "downloading", "failed", "next_air_date", "season_count", "last_air_date"}
			for _, k := range showKeep {
				if !bytes.Equal(fshow[k], gshow[k]) {
					t.Errorf("show key %s: full %s, grid %s", k, fshow[k], gshow[k])
				}
			}
			for _, k := range []string{"details_source", "season_choice", "pack_window", "air_time", "time_zone", "episode_group"} {
				if _, ok := gshow[k]; ok {
					t.Errorf("show: grid still carries %s", k)
				}
			}
			var fse, gse []map[string]json.RawMessage
			_ = json.Unmarshal(fshow["seasons"], &fse)
			_ = json.Unmarshal(gshow["seasons"], &gse)
			if len(gse) != len(fse) {
				t.Fatalf("show: %d seasons in grid, %d in full", len(gse), len(fse))
			}
			for j := range fse {
				for _, k := range []string{"number", "keep_up_to_date", "aired", "dropped"} {
					if !bytes.Equal(fse[j][k], gse[j][k]) {
						t.Errorf("season %d key %s: full %s, grid %s", j, k, fse[j][k], gse[j][k])
					}
				}
			}
		}
	}
	fullRaw, gridRaw := do(t, "GET", srv.URL+"/api/v1/titles", "", 200), do(t, "GET", srv.URL+"/api/v1/titles?grid=1", "", 200)
	if len(gridRaw)*10 > len(fullRaw)*7 {
		t.Errorf("grid %d bytes, full %d: want under 70 percent", len(gridRaw), len(fullRaw))
	}
}

// route: GET /api/v1/titles
func TestTitleSearchKeepsFullAndGridRows(t *testing.T) {
	srv, _, _ := setup(t)
	do(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	for _, shape := range []string{"", "grid=1"} {
		path := srv.URL + "/api/v1/titles?" + shape
		all := do(t, "GET", path, "", 200)
		match := do(t, "GET", path+"&q=dune", "", 200)
		if !bytes.Equal(all, match) || !bytes.Contains(match, []byte("Dune: Part Two")) {
			t.Errorf("%s: search and browse returned different title data", shape)
		}
		empty := do(t, "GET", path+"&q=absenttitle", "", 200)
		if string(bytes.TrimSpace(empty)) != `{"titles":[]}` {
			t.Errorf("%s: empty search returned %s", shape, empty)
		}
	}
}

// route: GET /api/v1/titles
func TestTitlesListKindFilter(t *testing.T) {
	t.Parallel()
	srv, s, _, _ := showSetup(t)
	do(t, "POST", srv.URL+"/api/v1/shows", `{"id":"tmdb:100"}`, 201)
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{
			Kind: "movie", GateDriver: "none", Name: "Dune", SortName: "dune",
			Aliases: []string{}, SourceIDs: map[string]string{"tmdb": "693134"},
			MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active",
		}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := mediafiles.RebuildTitleSearch(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	readKinds := func(path string) []string {
		var w struct {
			Titles []struct {
				Kind string `json:"kind"`
			} `json:"titles"`
		}
		if err := json.Unmarshal(do(t, "GET", srv.URL+path, "", 200), &w); err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(w.Titles))
		for i, x := range w.Titles {
			out[i] = x.Kind
		}
		return out
	}
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/api/v1/titles?kind=movie", []string{"movie"}},
		{"/api/v1/titles?kind=show", []string{"show"}},
		{"/api/v1/titles?grid=1&kind=movie", []string{"movie"}},
		{"/api/v1/titles?grid=1&kind=show", []string{"show"}},
		{"/api/v1/titles?brief=1&kind=movie", []string{"movie"}},
		{"/api/v1/titles?q=dune&kind=movie", []string{"movie"}},
		{"/api/v1/titles?q=dune&kind=show", []string{}},
	} {
		got := readKinds(tc.path)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.path, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: got %v, want %v", tc.path, got, tc.want)
			}
		}
	}
	do(t, "GET", srv.URL+"/api/v1/titles?kind=invalid", "", 400)
}

func TestTitlesListStopsOnCanceledContext(t *testing.T) {
	t.Parallel()
	_, s, q := setup(t)
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{
			Kind: "movie", GateDriver: "none", Name: "Canceled Movie", SortName: "canceled movie",
			Aliases: []string{}, SourceIDs: map[string]string{"tmdb": "1234"},
			MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active",
		}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: s, Queue: q})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/titles?grid=1", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	a.listTitles(rec, req)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("canceled request wrote status %d body %q", rec.Code, rec.Body.String())
	}
}

// route: GET /api/v1/titles
func TestTitlesGridDropsExtraFields(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	ask := askOf(t, r.ana.call("POST", "/api/v1/asks", `{"id":"tmdb:693134"}`, 201))
	r.owner.call("POST", "/api/v1/asks/"+itoa(ask.ID)+"/approve", "", 200)
	var list struct {
		Titles []map[string]json.RawMessage `json:"titles"`
	}
	if err := json.Unmarshal(r.owner.call("GET", "/api/v1/titles?grid=1", "", 200), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Titles) != 1 {
		t.Fatalf("got %d titles", len(list.Titles))
	}
	g := list.Titles[0]
	for _, k := range []string{"other_names", "original_language", "refreshed_at", "dropped_at", "people", "tags"} {
		if _, ok := g[k]; ok {
			t.Errorf("grid still carries %s", k)
		}
	}
	var asks []map[string]json.RawMessage
	if err := json.Unmarshal(g["asks"], &asks); err != nil || len(asks) != 1 {
		t.Fatalf("asks %s: %v", g["asks"], err)
	}
	for _, k := range []string{"title_id", "state", "asked_by", "people"} {
		if _, ok := asks[0][k]; !ok {
			t.Errorf("grid ask missing %s", k)
		}
	}
	for _, k := range []string{"name", "poster", "decided_by", "asked_at"} {
		if _, ok := asks[0][k]; ok {
			t.Errorf("grid ask still carries %s", k)
		}
	}
}

