package library

import (
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// when every known file of a small Library (or of one title) is
// renamed or moved inside its own title folder, one rescan marks the old
// paths missing. The new videos show the drive is mounted, so the
// dropped-mount guard must not hold the change back until a second rescan.
// Files gone with nothing new beside them still trip the guard.
func TestRescanMovedInTitleFolderMarksMissingFirstPass(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replace bool
	}{{"moved", true}, {"deleted", false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			adoptTree(t, lf.Path)
			svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
			ctx := context.Background()
			if res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}, {Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil || res[0].TitleID == 0 {
				t.Fatalf("%+v %v", res, err)
			}
			known, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "state = 'present'")
			if err != nil || len(known) < 2 {
				t.Fatalf("known %d %v", len(known), err)
			}
			for _, f := range known {
				old := filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
				if !tc.replace {
					if err := os.Remove(old); err != nil {
						t.Fatal(err)
					}
					continue
				}
				// Same title folder, new name in a new subfolder.
				top, _, _ := strings.Cut(f.RelativePath, "/")
				to := filepath.Join(lf.Path, top, "moved", "renamed-"+path.Base(f.RelativePath))
				if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(old, to); err != nil {
					t.Fatal(err)
				}
			}
			r, err := svc.Rescan(ctx, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var missing int
			_ = s.Read().QueryRow("SELECT count(*) FROM files WHERE state = 'missing'").Scan(&missing)
			if tc.replace {
				if r.Unreachable != 0 || r.Missing != len(known) || missing != len(known) {
					t.Fatalf("one rescan: %+v, %d of %d missing", r, missing, len(known))
				}
				return
			}
			if r.Unreachable != 1 || r.Missing != 0 || missing != 0 {
				t.Fatalf("guard: %+v, %d missing", r, missing)
			}
		})
	}
}

// A rescan from one title's page weighs "most files gone" against the
// whole Library folder. Taking one title's files off the disk by hand is a
// delete, so they show as missing at once; the same loss across the whole
// folder still trips the dropped-mount guard.
func TestRescanTitleMarksItsDeletedFilesMissing(t *testing.T) {
	for _, tc := range []struct {
		name        string
		adoptHeat   bool
		dropHeat    bool
		missing     int
		unreachable int
	}{
		{"other title still on disk", true, false, 3, 0},
		{"only title in the folder", false, false, 3, 0},
		{"other titles gone too", true, true, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			adoptTree(t, lf.Path)
			svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) }}
			ctx := context.Background()
			choices := []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}}
			if tc.adoptHeat {
				choices = append(choices, AdoptChoice{Folder: "Heat (1995) {tmdb-949}", TMDB: "949"})
			}
			if _, err := svc.Adopt(ctx, lf.ID, choices, domain.System); err != nil {
				t.Fatal(err)
			}
			var dune int64
			if err := s.Read().QueryRow(`SELECT t.id FROM titles t WHERE t.name LIKE 'Dune%'`).Scan(&dune); err != nil {
				t.Fatal(err)
			}
			// Dune has three known files, as a show with a few episodes would.
			for _, p := range []string{"Dune - Part Two (2024)/extra-1.mkv", "Dune - Part Two (2024)/extra-2.mkv"} {
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by)
						SELECT created_at, created_by, updated_at, updated_by, '[]', version_id, ?, size, added_at, 'adopted', 'none' FROM files
						WHERE relative_path LIKE 'Dune%' AND role = 'main' LIMIT 1`, p)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			_ = os.RemoveAll(filepath.Join(lf.Path, "Dune - Part Two (2024)"))
			if err := os.MkdirAll(filepath.Join(lf.Path, "Dune - Part Two (2024)"), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.dropHeat {
				_ = os.RemoveAll(filepath.Join(lf.Path, "Heat (1995) {tmdb-949}"))
			}
			r, err := svc.RescanTitle(ctx, dune, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var missing int
			_ = s.Read().QueryRow("SELECT count(*) FROM files WHERE state = 'missing' AND relative_path LIKE 'Dune%'").Scan(&missing)
			if r.Unreachable != tc.unreachable || r.Missing != tc.missing || missing != tc.missing {
				t.Fatalf("title rescan: %+v, %d missing", r, missing)
			}
		})
	}
}
