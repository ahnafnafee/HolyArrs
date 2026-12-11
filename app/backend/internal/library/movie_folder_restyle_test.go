package library

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const restyleRelease = "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS"

func restyleMovie(t *testing.T, s *database.Store, lf mediafiles.LibraryFolder, folder string) int64 {
	t.Helper()
	id, err := AddMovie(context.Background(), s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET folder_name = ? WHERE title_id = ?", folder, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	putFile(t, s, lf, id, folder+"/"+restyleRelease+".mkv", restyleRelease, "imported")
	return id
}

// #1633: a changed folder pattern with no file words renames the movie
// folder too, once, with the rest of the folder and the Version's folder.
func TestRenameMovieFolderFollowsNewPattern(t *testing.T) {
	for _, c := range []struct {
		name, old, want string
		genre           bool
	}{
		{"plain", "Dune - Part Two (2024)", "Dune - Part Two [2024]", false},
		{"own name", "My own Dune folder", "Dune - Part Two [2024]", false},
		{"inside a folder of the user's", "Sets/Dune", "Sets/Dune - Part Two [2024]", false},
		{"grouping turned on too", "Dune - Part Two (2024)", "Science Fiction/Dune - Part Two [2024]", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			ctx := context.Background()
			id := restyleMovie(t, s, lf, c.old)
			if c.genre {
				groupByGenre(t, s, true)
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec(`UPDATE titles SET genres = '["Science Fiction"]' WHERE id = ?`, id)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(c.old), "poster.jpg"), "x")
			setFolderPattern(t, s, "{title} [{year}]")
			svc := &Service{Store: s, Now: func() time.Time { return now }}
			plan, err := PlanRename(ctx, s.Read(), []int64{id})
			if err != nil || len(plan) != 1 || !strings.HasPrefix(plan[0].To, c.want+"/") {
				t.Fatalf("%+v %v", plan, err)
			}
			if _, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
				t.Fatal(err)
			}
			vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
			if vs[0].FolderName != c.want {
				t.Fatalf("version folder %q", vs[0].FolderName)
			}
			if !exists(filepath.Join(lf.Path, filepath.FromSlash(c.want), "poster.jpg")) || exists(filepath.Join(lf.Path, filepath.FromSlash(c.old))) {
				t.Fatal("the folder did not move as a whole")
			}
			if again, _ := PlanRename(ctx, s.Read(), []int64{id}); len(again) != 0 {
				t.Fatalf("again %+v", again)
			}
		})
	}
}

// A folder shared with other movies is not this movie's to rename.
func TestRenameSharedFolderKeepsItsName(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id := restyleMovie(t, s, lf, "Collection")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET shared_folder = 1 WHERE title_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	for _, st := range plan {
		if st.To != "" && !strings.HasPrefix(st.To, "Collection/") {
			t.Fatalf("%+v", st)
		}
	}
}

// A second copy keeps the [label] that tells its folder apart.
func TestRenameSecondCopyKeepsItsLabel(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id := restyleMovie(t, s, lf, "Dune - Part Two (2024) [4K]")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET is_main = 0, label = '4K' WHERE title_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	setFolderPattern(t, s, "{title} [{year}]")
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	if len(plan) != 1 || !strings.HasPrefix(plan[0].To, "Dune - Part Two [2024] [4K]/") {
		t.Fatalf("%+v", plan)
	}
}

// Two movies that get one folder name never end up in one folder, and the
// one that stays says why.
func TestRenameTwoMoviesOneFolderName(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	a := restyleMovie(t, s, lf, "Dune - Part Two (2024)")
	other := dune
	other.IDs = map[string]string{"tmdb": "1"}
	b, err := AddMovie(ctx, s, other, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET folder_name = 'Other Dune' WHERE title_id = ?", b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	putFile(t, s, lf, b, "Other Dune/"+restyleRelease+".mkv", restyleRelease, "imported")
	setFolderPattern(t, s, "{title} [{year}]")
	plan, err := PlanRename(ctx, s.Read(), []int64{a, b})
	if err != nil || len(plan) != 2 {
		t.Fatalf("%+v %v", plan, err)
	}
	moved, kept := 0, 0
	for _, st := range plan {
		if strings.HasPrefix(st.To, "Dune - Part Two [2024]/") {
			moved++
		}
		if st.FolderKept != "" {
			kept++
		}
	}
	if moved != 1 || kept != 1 {
		t.Fatalf("moved %d kept %d: %+v", moved, kept, plan)
	}
}

// A folder name another Version already holds (its folder not on disk
// now) is never taken: the folder stays and says why.
func TestRenameFolderNameHeldByAnotherVersion(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id := restyleMovie(t, s, lf, "Dune - Part Two (2024)")
	other := dune
	other.IDs = map[string]string{"tmdb": "1"}
	b, err := AddMovie(ctx, s, other, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET folder_name = 'Dune - Part Two [2024]' WHERE title_id = ?", b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	setFolderPattern(t, s, "{title} [{year}]")
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	if len(plan) != 1 || !strings.HasPrefix(plan[0].To, "Dune - Part Two (2024)/") || !strings.Contains(plan[0].FolderKept, "already uses") {
		t.Fatalf("%+v", plan)
	}
}

// The reporter's case: the Jellyfin style ({tmdbid-...}, no file words).
func TestRenameMovieFolderJellyfinStyle(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id := restyleMovie(t, s, lf, "Dune - Part Two (2024)")
	setFolderPattern(t, s, "{title} ({year}) [tmdbid-{tmdb}]")
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	if len(plan) != 1 || !strings.HasPrefix(plan[0].To, "Dune - Part Two (2024) [tmdbid-693134]/") {
		t.Fatalf("%+v", plan)
	}
}

// A scan noted the extras video as a found file (tied to nothing): the
// Extras folder still moves with the movie, and the note's row follows.
func TestRenameMovieFolderTakesNotedExtras(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id := restyleMovie(t, s, lf, "Dune - Part Two (2024)")
	note := putFile(t, s, lf, id, "Dune - Part Two (2024)/Extras/making of.mkv", "making of", "found")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET slot_ids = '[]' WHERE id = ?", note.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	setFolderPattern(t, s, "{title} [{year}]")
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	plan, _ := PlanRename(ctx, s.Read(), []int64{id})
	var main []RenameStep
	for _, st := range plan {
		if st.FileID != note.ID {
			main = append(main, st)
		}
	}
	if len(main) != 1 || !strings.HasPrefix(main[0].To, "Dune - Part Two [2024]/") {
		t.Fatalf("%+v", plan)
	}
	if _, err := svc.ApplyRename(ctx, main, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(lf.Path, "Dune - Part Two [2024]", "Extras", "making of.mkv")) || exists(filepath.Join(lf.Path, "Dune - Part Two (2024)")) {
		t.Fatal("the Extras folder stayed behind")
	}
	var p string
	_ = s.Read().QueryRow("SELECT relative_path FROM files WHERE id = ?", note.ID).Scan(&p)
	if p != "Dune - Part Two [2024]/Extras/making of.mkv" {
		t.Fatalf("note row %q", p)
	}
}
