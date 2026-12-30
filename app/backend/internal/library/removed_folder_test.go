package library

import (
	"cmp"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func mainFolderOf(t *testing.T, s *database.Store, id int64) (folder string) {
	t.Helper()
	if err := s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ? AND is_main = 1", id).Scan(&folder); err != nil {
		t.Fatal(err)
	}
	return folder
}

// A movie deleted with its files kept, then added again, gets the folder its
// files are in, also when the naming setup would call it something else, and the
// scan finds them. While a movie is in the Library nobody else gets its folder.
func TestAddAgainUsesTheFolderOfTheDeletedMovie(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	const folder = "Dune.Part.Two.2024"
	writeFile(t, filepath.Join(lf.Path, folder, "Dune.Part.Two.2024.1080p.BluRay.x264-GRP.mkv"), "video")
	svc := &Service{Store: s, Now: now.UTC}
	add := func(tmdb string) int64 {
		t.Helper()
		m := dune
		m.IDs = map[string]string{"tmdb": tmdb}
		id, err := AddMovie(ctx, s, m, AddOptions{}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	inLibrary := func(id int64) {
		t.Helper()
		if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
			t.Fatal(err)
		}
		var state mediafiles.SlotState
		if err := s.Read().QueryRow("SELECT state FROM slots WHERE version_id IN (SELECT id FROM versions WHERE title_id = ? AND is_main = 1)", id).Scan(&state); err != nil || state != mediafiles.SlotInLibrary {
			t.Errorf("the movie is %q (%v), want %q", state, err, mediafiles.SlotInLibrary)
		}
	}
	first := add("693134")
	if got := mainFolderOf(t, s, first); got != folder {
		t.Fatalf("first add: folder %q", got)
	}
	inLibrary(first)
	if got := mainFolderOf(t, s, add("999001")); got == folder {
		t.Fatal("another movie of that name got the folder of one in the Library")
	}
	if _, err := svc.Remove(ctx, first, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	again := add("693134")
	if got := mainFolderOf(t, s, again); got != folder {
		t.Errorf("added again: folder %q, want %q", got, folder)
	}
	inLibrary(again)
}

// Only the same movie gets the folder of a deleted one back, and each of its
// copies gets its own.
func TestAddAfterADeleteTakesNobodyElsesFolder(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name      string
		before    string   // on disk at the first add
		after     []string // on disk at the second add
		other     bool     // the second add is another movie of that name
		change    string   // to the first movie, before it is deleted
		fourK     bool     // the main copy is the 4K one
		second    string   // the label of the other copy, 4K when empty
		neighbour bool     // a second movie shares the first one's folder, and is deleted too
		main, big string   // the folders of the second add
	}{
		{name: "another movie, folder without a year", before: "Twin", other: true, main: "Twin (2002)", big: "Twin (2002) [4K]"},
		{name: "another movie, a year later", before: "Twin.2001", other: true, main: "Twin (2002)", big: "Twin (2002) [4K]"},
		{name: "only the 4K copy has a folder", after: []string{"Twin (2001) [4K]"}, main: "Twin (2001)", big: "Twin (2001) [4K]"},
		{name: "both copies have one", before: "Twin.2001", after: []string{"Twin.2001 [4K]"}, main: "Twin.2001", big: "Twin.2001 [4K]"},
		{name: "the 4K copy had become the main one", after: []string{"Twin (2001) [4K]"}, main: "Twin (2001)", big: "Twin (2001) [4K]",
			change: "UPDATE versions SET is_main = 1 - is_main WHERE title_id = ?"},
		{name: "and was given another label", after: []string{"Twin (2001) [4K]"}, main: "Twin (2001)", big: "Twin (2001) [4K]",
			change: "UPDATE versions SET is_main = 1 - is_main, label = CASE label WHEN '4K' THEN 'UHD' ELSE label END WHERE title_id = ?"},
		{name: "the main copy is the 4K one", before: "Twin.2001 [4K]", fourK: true, second: "Extended", main: "Twin.2001 [4K]", big: "Twin.2001 [4K] [Extended]"},
		{name: "an extended copy had become the main one", second: "Extended", after: []string{"Twin (2001) [Extended]"}, main: "Twin (2001)", big: "Twin (2001) [Extended]",
			change: "UPDATE versions SET is_main = 1 - is_main WHERE title_id = ?"},
		{name: "a folder shared with other films", before: "Twin.2001", main: "Twin (2001)", big: "Twin (2001) [4K]",
			change: "UPDATE versions SET shared_folder = 1 WHERE title_id = ? AND is_main = 1"},
		{name: "a new folder beside the old one", before: "Twin.2001", after: []string{"Twin 2001"}, main: "Twin 2001", big: "Twin 2001 [4K]"},
		{name: "another deleted movie has the folder too", before: "Twin.2001", main: "Twin (2001)", big: "Twin (2001) [4K]",
			neighbour: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			dirs := func(names ...string) {
				t.Helper()
				for _, n := range names {
					if n == "" {
						continue
					}
					if err := os.MkdirAll(filepath.Join(lf.Path, n), 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			add := func(tmdb string, year int) int64 {
				t.Helper()
				label := cmp.Or(c.second, "4K")
				id, err := AddMovie(ctx, s, metadata.Movie{Name: "Twin", Year: year, IDs: map[string]string{"tmdb": tmdb}},
					AddOptions{MainFourK: c.fourK, MoreVersions: []VersionInput{{Label: label, LibraryFolderID: lf.ID}}}, nil, now, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			dirs(c.before)
			first := add("1", 2001)
			if got := mainFolderOf(t, s, first); c.before != "" && got != c.before {
				t.Fatalf("first add: folder %q", got)
			}
			dirs(c.after...)
			if c.change != "" {
				if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(c.change, first); return err }); err != nil {
					t.Fatal(err)
				}
			}
			gone := []int64{first}
			if c.neighbour {
				id, err := AddMovie(ctx, s, metadata.Movie{Name: "Else", Year: 1999, IDs: map[string]string{"tmdb": "9"}}, AddOptions{MoreVersions: []VersionInput{}}, nil, now, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE versions SET folder_name = ?, shared_folder = 1 WHERE title_id = ?", c.before, id)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				gone = append(gone, id)
			}
			for _, id := range gone {
				if _, err := (&Service{Store: s, Now: now.UTC}).Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			tmdb, year := "1", 2001
			if c.other {
				tmdb, year = "2", 2002
			}
			id := add(tmdb, year)
			var big string
			if err := s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ? AND is_main = 0", id).Scan(&big); err != nil {
				t.Fatal(err)
			}
			if got := mainFolderOf(t, s, id); got != c.main || big != c.big {
				t.Errorf("folders %q and %q, want %q and %q", got, big, c.main, c.big)
			}
		})
	}
}
