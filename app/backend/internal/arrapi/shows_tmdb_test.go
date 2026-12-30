package arrapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestAddOneSeries_TMDBFallback(t *testing.T) {
	r := newPinRig(t)
	h := &handler{Deps: Deps{Store: r.st}, side: "sonarr"}

	// Neither id present is rejected.
	_, f, err := h.addOneSeries(context.Background(), seriesIn{}, domain.System)
	if err != nil || f == nil || f.PropertyName != "TvdbId" || f.ErrorMessage != "send the show's TVDB or TMDB id" {
		t.Fatalf("missing ids: fail=%+v err=%v", f, err)
	}

	// A show already in the library with only a TMDB id is detected via the fallback.
	r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state, keep_up_to_date) VALUES (?, '{}', ?, '{}', 'show', 'TMDB Only Show', 'tmdb only show', '{"tmdb":"555"}', 'tmdb', 'by_hand', 'active', 1)`,
		pinStamp, pinStamp)
	_, f, err = h.addOneSeries(context.Background(), seriesIn{TmdbID: 555}, domain.System)
	if err != nil || f == nil || f.PropertyName != "TmdbId" || f.ErrorCode != "AlreadyInLibrary" || f.AttemptedValue != int64(555) {
		t.Fatalf("existing tmdb show: fail=%+v err=%v", f, err)
	}
}

// tmdbOnlyShow is a show details source that knows one show, by its TMDB id.
type tmdbOnlyShow struct{}

func (tmdbOnlyShow) Name() string { return "tmdb" }
func (tmdbOnlyShow) SearchShows(context.Context, string) ([]metadata.Show, error) {
	return nil, nil
}
func (tmdbOnlyShow) Show(_ context.Context, id string) (metadata.Show, error) {
	if id != "tmdb:777" {
		return metadata.Show{}, metadata.ErrShowNotFound
	}
	return metadata.Show{Source: "tmdb", Name: "Lab Show", IDs: map[string]string{"tmdb": "777"}}, nil
}

// noShows is a show details source that knows no show.
type noShows struct{ tmdbOnlyShow }

func (noShows) Show(context.Context, string) (metadata.Show, error) {
	return metadata.Show{}, metadata.ErrShowNotFound
}

// An app adds a new show by its TMDB id alone, as a number or as text, also
// when shows get their details from TVDB, which does not know it, and when a
// show in the Library has that number copied from its TVDB id. A TVDB id sent
// beside it wins, whatever the TMDB id looks like.
func TestAddSeries_ByTMDBAlone(t *testing.T) {
	r := newPinRig(t)
	r.exec(`UPDATE settings SET value = 'tvdb' WHERE key = 'show_details_source'`)
	if d, err := library.ReadShowDefaults(context.Background(), r.st.Read()); err != nil || d.Source != "tvdb" {
		t.Fatalf("details source %q, %v", d.Source, err)
	}
	r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state, keep_up_to_date) VALUES (?, '{}', ?, '{}', 'show', 'Other Show', 'other show', '{"tvdb":"777","tmdb":"777"}', 'tvdb', 'by_hand', 'active', 1)`,
		pinStamp, pinStamp)
	lib := &library.Service{Store: r.st, Queue: jobs.New(r.st, jobs.Options{}), Now: func() time.Time { return pinClock },
		Shows: metadata.ShowSources{"tmdb": tmdbOnlyShow{}, "tvmaze": noShows{}, "tvdb": noShows{}}}
	r.son = Sonarr(Deps{Store: r.st, Library: lib, Now: func() time.Time { return pinClock }})
	var path string
	if err := r.st.Read().QueryRow("SELECT path FROM library_folders WHERE id = ?", r.folder).Scan(&path); err != nil {
		t.Fatal(err)
	}
	folder, _ := json.Marshal(path)
	body := func(ids string) string {
		return fmt.Sprintf(`{%s,"title":"Lab Show","qualityProfileId":%d,"rootFolderPath":%s}`, ids, r.rules, folder)
	}
	for _, c := range []struct {
		name, ids string
		code      int
		says      string
	}{
		{"text that is no number", `"tmdbId":"abc"`, 400, "send the show's TVDB or TMDB id"},
		{"a TVDB id wins", `"tvdbId":5,"tmdbId":777`, 400, "no show with this TVDB id was found"},
		{"a TVDB id beside odd text", `"tvdbId":5,"tmdbId":"abc"`, 400, "no show with this TVDB id was found"},
		{"unknown, as a number", `"tmdbId":999`, 400, "no show with this TMDB id was found"},
		{"added, as text", `"tmdbId":"777"`, 201, `"tmdbId":777`},
	} {
		code, got := r.send("POST", "series", body(c.ids))
		if code != c.code || !strings.Contains(string(got), c.says) {
			t.Errorf("%s: %d %s", c.name, code, got)
		}
	}
	var n int
	if err := r.st.Read().QueryRow("SELECT count(*) FROM titles WHERE kind = 'show' AND name = 'Lab Show' AND json_extract(source_ids, '$.tmdb') = '777'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("shows stored: %d, %v", n, err)
	}
}
