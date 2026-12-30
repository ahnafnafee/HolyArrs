package shows

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An episode whose file was deleted by hand kept counting as in the
// Library on the show's page after a rescan had marked the file missing.
func TestMissingFileIsSaidByCountsAndSlots(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id := adoptCopper(t, svc, tmdb, lf)
	var ti mediafiles.Title
	load := func() {
		if err := database.Get(ctx, s.Read(), "titles", id, &ti); err != nil {
			t.Fatal(err)
		}
	}
	load()

	// Season 1, on the show's own page and in the Library list.
	check := func(when string, in, gone int) {
		t.Helper()
		one, err := InfoOf(ctx, s.Read(), ti)
		if err != nil {
			t.Fatal(err)
		}
		all, err := InfosOf(ctx, s.Read(), []mediafiles.Title{ti})
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]*Info{"page": one, "list": all[id]} {
			var season SeasonSummary
			for _, x := range got.Seasons {
				if x.Number == 1 {
					season = x
				}
			}
			if season.InLibrary != in || season.FileMissing != gone || got.FileMissing != gone || got.InLibrary != 12+in {
				t.Errorf("%s, %s: season %d in %d gone, show %d in %d gone; want %d in %d gone", when, name,
					season.InLibrary, season.FileMissing, got.InLibrary, got.FileMissing, in, gone)
			}
		}
	}
	m := http.NewServeMux()
	(&EpisodeHandlers{Store: s, Lib: svc.Service, Fail: func(w http.ResponseWriter, err error) { ShowError(w, err, nil) },
		Trim:    func(context.Context, map[int64][]EpisodeSlot) {},
		TitleID: func(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool) { return ti, true }}).Routes(m)
	missingSlots := func() []int64 {
		t.Helper()
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/titles/"+strconv.FormatInt(id, 10)+"/episodes", nil))
		var body struct {
			Episodes []EpisodeView `json:"episodes"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		var out []int64
		for _, e := range body.Episodes {
			for _, sl := range e.Slots {
				if sl.FileMissing {
					out = append(out, e.ID)
				}
			}
		}
		return out
	}
	check("adopted", 12, 0)

	// The drive is away: the rescan records nothing, so nothing is called missing.
	away := lf.Path + "-away"
	if err := os.Rename(lf.Path, away); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	check("drive away", 12, 0)
	if err := os.Rename(away, lf.Path); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(lf.Path, "Copper Valley (2020)", "Season 1", "Copper.Valley.S01E02.1080p.WEB.mkv")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.RescanTitle(ctx, id, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("rescan %+v %v", r, err)
	}
	check("file deleted", 11, 1)
	ep := episodes(t, s, id)["S01E02"].ItemID
	if got := missingSlots(); len(got) != 1 || got[0] != ep {
		t.Fatalf("slots said to be missing their file: %v, want episode %d", got, ep)
	}

	// With another episode order the seasons are counted by a second path.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE titles SET episode_group_id = 'g1' WHERE id = ?", id); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1) WHERE title_id = ?
			AND part_id IN (SELECT id FROM parts WHERE title_id = ? AND number = 1)`, id, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	load()
	ss, err := Seasons(ctx, s.Read(), id, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].InLibrary != 11 || ss[0].FileMissing != 1 {
		t.Fatalf("by episode order: %+v", ss)
	}
}

// Each Version counts its own missing files, and one without any says zero:
// the page lays a Version's counts over the main Version's.
func TestMissingFileCountsPerVersion(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id := adoptCopper(t, svc, tmdb, lf)
	ep := episodes(t, s, id)["S01E02"].ItemID
	on := true
	uhd, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "4K", LibraryFolderID: lf.ID, KeepUpToDate: &on}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var main int64
	second := uhd.ID
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT id FROM versions WHERE title_id = ? AND is_main = 1", id).Scan(&main); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE files SET state = 'missing' WHERE id = (SELECT file_id FROM slots WHERE item_id = ? AND version_id = ?)", ep, main)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var ti mediafiles.Title
	if err := database.Get(ctx, s.Read(), "titles", id, &ti); err != nil {
		t.Fatal(err)
	}
	ss, err := Seasons(ctx, s.Read(), id, now)
	if err == nil {
		err = AddVersionCounts(ctx, s.Read(), ti, ss, now)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ss {
		if x.Number != 1 {
			continue
		}
		if x.ByVersion[main].FileMissing != 1 || x.ByVersion[main].InLibrary != 11 || x.ByVersion[second].FileMissing != 0 {
			t.Fatalf("per Version: %+v", x.ByVersion)
		}
		out, err := json.Marshal(x.ByVersion[second])
		var sent map[string]any
		if err == nil {
			err = json.Unmarshal(out, &sent)
		}
		if _, ok := sent["file_missing"]; err != nil || !ok {
			t.Fatalf("a Version with nothing missing must still say so: %s %v", out, err)
		}
		return
	}
	t.Fatal("no season 1")
}
