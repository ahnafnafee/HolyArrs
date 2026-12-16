package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// addArtistsAndMovies adds n artists with three albums in December 2026 each,
// and n movies with one file on disk each.
func addArtistsAndMovies(t *testing.T, s *database.Store, dir string, from, n int) {
	t.Helper()
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var lf int64
		if err := tx.QueryRow("SELECT id FROM library_folders WHERE path = ?", dir).Scan(&lf); err == sql.ErrNoRows {
			res, err := tx.Exec(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, kind, path, health, label) VALUES ('2026-10-01T00:00:00Z','{}','2026-10-01T00:00:00Z','{}','movie',?,'ok','Movies')`, dir)
			if err != nil {
				return err
			}
			lf, _ = res.LastInsertId()
		} else if err != nil {
			return err
		}
		var pr int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&pr); err != nil {
			return err
		}
		for i := from; i < from+n; i++ {
			res, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date)
				VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'artist', ?, 'a', 2020, 'musicbrainz', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`, fmt.Sprint("Artist ", i))
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			for k := 0; k < 3; k++ {
				if _, err := tx.Exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, name, source_ids, included, keep_up_to_date, release_date, release_type)
					VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', ?, 'album', ?, '{}', 1, 1, ?, 'Album')`, id, fmt.Sprint("Album ", k), fmt.Sprintf("2026-12-%02dT00:00:00Z", 1+k*5)); err != nil {
					return err
				}
			}
			folder := fmt.Sprint("Movie ", i, " (2020)")
			if err := os.MkdirAll(filepath.Join(dir, folder), 0o777); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, folder, "m.mkv"), []byte("x"), 0o666); err != nil {
				return err
			}
			res, err = tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date)
				VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'movie', ?, 'm', 2020, 'tmdb', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`, fmt.Sprint("Movie ", i))
			if err != nil {
				return err
			}
			mid, _ := res.LastInsertId()
			v := &mediafiles.Version{TitleID: mid, Label: "Main", PickRulesID: pr, LibraryFolderID: lf, FolderName: folder, IsMain: true, KeepUpToDate: true}
			if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, slot_ids)
				VALUES ('2026-10-01T00:00:00Z','{}','2026-10-01T00:00:00Z','{}',?,?,1,'2026-10-01T00:00:00Z','{}','[]','{}','imported','none','main','present','[]')`, v.ID, folder+"/m.mkv"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The Calendar's albums and the rename preview read the same number of
// times for 5 or 40 artists and movies: no read per album or per file.
func TestCalendarAndRenameReadsDoNotGrow(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx, dir := context.Background(), t.TempDir()
	c := countingReads(t, s)
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	measure := func() (cal, plan int64, albums int, steps int) {
		cal = c.reads(func() {
			es, err := calendarAlbums(ctx, c.db, from, to)
			if err != nil {
				t.Fatal(err)
			}
			albums = len(es)
		})
		plan = c.reads(func() {
			ps, err := PlanRename(ctx, c.db, nil)
			if err != nil {
				t.Fatal(err)
			}
			steps = len(ps)
		})
		return
	}
	addArtistsAndMovies(t, s, dir, 0, 5)
	cal5, plan5, albums5, steps5 := measure()
	addArtistsAndMovies(t, s, dir, 5, 35)
	cal40, plan40, albums40, steps40 := measure()
	if albums5 != 15 || albums40 != 120 || steps5 != 5 || steps40 != 40 {
		t.Fatalf("albums %d/%d, steps %d/%d; want 15/120 and 5/40", albums5, albums40, steps5, steps40)
	}
	if cal40 != cal5 {
		t.Errorf("calendar albums: %d reads for 5 artists, %d for 40; want the same", cal5, cal40)
	}
	if plan40 != plan5 {
		t.Errorf("rename preview: %d reads for 5 movies, %d for 40; want the same", plan5, plan40)
	}
}
