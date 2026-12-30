package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie the Library has stays put in a collection folder, with its
// subtitle and .nfo, whether its file is present or marked missing; the
// loose movies next to it still move.
func TestTidyLeavesLibraryMoviesInACollectionFolder(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	at := func(rel string) string { return filepath.Join(lf.Path, filepath.FromSlash(rel)) }
	owned := "Marvel/Dune Part Two (2024).mkv"
	for _, rel := range []string{owned, "Marvel/Dune Part Two (2024).en.srt", "Marvel/Dune Part Two (2024).nfo",
		"Marvel/Dune Part Two (2024)-trailer.mp4", "Marvel/Dune Part Two (2024) cd2.mkv", "Marvel/Dune.Part.Two.2024.2160p.mkv",
		"Marvel/Alien (1979).mkv", "Marvel/Alien (1979).en.srt", "Marvel/Heat (1995).mkv"} {
		writeFile(t, at(rel), rel)
	}
	if _, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: &Adoption{FolderName: "Marvel", SharedFolder: true, File: owned, Size: 1}}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"present", "missing"} {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = ?", state)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		p, err := PlanTidy(ctx, s.Read(), lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Moves) != 2 || len(p.Blocked) != 0 || p.Moves[0].Year == 2024 || p.Moves[1].Year == 2024 {
			t.Fatalf("%s: plan %+v", state, p.Moves)
		}
	}
	p, _ := PlanTidy(ctx, s.Read(), lf.ID)
	if res, err := ApplyTidy(ctx, s, lf.ID, p.Hash, domain.System); err != nil || res.Moved != 3 || len(res.Failed) != 0 {
		t.Fatalf("apply %+v %v", res, err)
	}
	for _, rel := range []string{owned, "Marvel/Dune Part Two (2024).en.srt", "Marvel/Dune Part Two (2024).nfo",
		"Marvel/Dune Part Two (2024)-trailer.mp4", "Marvel/Dune Part Two (2024) cd2.mkv", "Marvel/Dune.Part.Two.2024.2160p.mkv"} {
		if !exists(at(rel)) {
			t.Fatalf("%s moved", rel)
		}
	}
}

// adoptThenLose adopts Dune from its file, whose file is then no longer on disk.
func adoptThenLose(t *testing.T, s *database.Store, lf mediafiles.LibraryFolder, a Adoption) {
	t.Helper()
	at := filepath.Join(lf.Path, filepath.FromSlash(a.File))
	writeFile(t, at, "dune")
	if _, err := AddMovie(context.Background(), s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: &a}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
}

// Another file of the Library's movie with the same name stays too, with the
// files named after both, also while the Library's own file is marked missing.
func TestTidyLeavesAnotherCopyOfALibraryMovie(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	at := func(rel string) string { return filepath.Join(lf.Path, filepath.FromSlash(rel)) }
	for _, rel := range []string{"Dune Part Two (2024).mkv", "Dune Part Two (2024).nfo", "Alien (1979).mkv", "Heat (1995).mkv"} {
		writeFile(t, at("Marvel/"+rel), rel)
	}
	adoptThenLose(t, s, lf, Adoption{FolderName: "Marvel", SharedFolder: true, File: "Marvel/Dune Part Two (2024).mp4", Size: 1})
	p, err := PlanTidy(ctx, s.Read(), lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Moves) != 2 {
		t.Fatalf("plan %+v", p.Moves)
	}
	for _, m := range p.Moves {
		if m.Year == 2024 || len(m.Files) != 0 {
			t.Fatalf("move %+v", m)
		}
	}
}

// The import page offers Tidy only for the movies it would move. One the
// Library has is not counted. A rescan notes the other videos in that movie's
// folder; a note is not a movie in the Library, so those still count and move.
// With nothing left the offer is gone.
func TestLooseMoviesLeavesOutLibraryMovies(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	at := func(rel string) string { return filepath.Join(lf.Path, filepath.FromSlash(rel)) }
	// Marvel was imported as the folder of its one movie; more came later.
	owned := "Marvel/Dune Part Two (2024).mkv"
	writeFile(t, at(owned), "d")
	if _, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: &Adoption{FolderName: "Marvel", File: owned, Size: 1}}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		a, err := PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		p, err := PlanTidy(ctx, s.Read(), lf.ID)
		if err != nil || a.LooseMovies != want || len(p.Moves) != want {
			t.Fatalf("offered %d, would move %+v, want %d (%v)", a.LooseMovies, p.Moves, want, err)
		}
	}
	writeFile(t, at("Marvel/Alien (1979).mkv"), "a")
	writeFile(t, at("Marvel/Heat (1995).mkv"), "h")
	check(2)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	var notes int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE slot_ids = '[]'").Scan(&notes); err != nil || notes != 2 {
		t.Fatalf("the rescan noted %d videos, want 2 (%v)", notes, err)
	}
	check(2)
	p, _ := PlanTidy(ctx, s.Read(), lf.ID)
	if res, err := ApplyTidy(ctx, s, lf.ID, p.Hash, domain.System); err != nil || res.Moved != 2 || !exists(at(owned)) {
		t.Fatalf("apply %+v %v", res, err)
	}
	check(0)
}

// A name with an accent is the same file whether the disk or the record
// writes it as one letter or as a letter and an accent (macOS, some shares).
func TestTidyKnowsAnAccentWrittenEitherWay(t *testing.T) {
	const one, two = "Am\u00e9lie (2001).mkv", "Ame\u0301lie (2001).mkv"
	for _, c := range [][2]string{{one, two}, {two, one}} {
		root := t.TempDir()
		for _, n := range []string{c[0], "Alien (1979).mkv", "Heat (1995).mkv"} {
			writeFile(t, filepath.Join(root, "Marvel", n), n)
		}
		kept := keepMovies(map[string]mediafiles.AdoptedFileOwner{"Marvel/" + c[1]: {TitleID: 1, Assigned: true}}, nil, false)
		p := planTidy(mediafiles.NamingSettings{}, root, kept, false)
		if len(p.Moves)+len(p.Blocked) != 2 || LooseMovieCount(root, []string{"Marvel"}, kept) != 2 {
			t.Fatalf("on disk %q: moves %+v blocked %+v", c[0], p.Moves, p.Blocked)
		}
	}
}

// Files at the top of the Library folder follow the same rule: another copy of
// a movie the Library has is not offered a tidy that would leave it there.
func TestLooseTopLeavesOutAnotherCopy(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	for _, n := range []string{"Dune Part Two (2024).mkv", "Alien (1979).mkv", "Heat (1995).mkv"} {
		writeFile(t, filepath.Join(lf.Path, n), n)
	}
	adoptThenLose(t, s, lf, Adoption{File: "Dune Part Two (2024).mp4", Size: 1})
	a, err := PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := PlanTidy(ctx, s.Read(), lf.ID); err != nil || a.LooseTop != 2 || len(p.Moves) != 2 {
		t.Fatalf("offered %d, would move %+v (%v)", a.LooseTop, p.Moves, err)
	}
}

// A movie without a folder keeps its file also while the file is only a note,
// as after it was gone for one scan with "look again" on.
func TestTidyLeavesALooseMovieThatIsANote(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	own := "Dune Part Two (2024).mkv"
	for _, n := range []string{own, "Alien (1979).mkv", "Heat (1995).mkv"} {
		writeFile(t, filepath.Join(lf.Path, n), n)
	}
	if _, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: &Adoption{File: own, Size: 1}}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET slot_ids = '[]', origin = 'found'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	p, err := PlanTidy(ctx, s.Read(), lf.ID)
	if err != nil || len(p.Moves) != 2 || p.Moves[0].From == own || p.Moves[1].From == own {
		t.Fatalf("plan %+v %v", p.Moves, err)
	}
}

// Upper and lower case in a file's name count as the disk counts them.
func TestTidyKeepsByTheDisksCase(t *testing.T) {
	owned := map[string]mediafiles.AdoptedFileOwner{FolderKey("Marvel/Dune.mkv", true): {TitleID: 1, Assigned: true}}
	if !keepMovies(owned, nil, true).holds("MARVEL/dune.MKV") {
		t.Fatal("a disk that ignores case: the same file would move")
	}
	owned = map[string]mediafiles.AdoptedFileOwner{"Marvel/Dune.mkv": {TitleID: 1, Assigned: true}}
	if k := keepMovies(owned, nil, false); k.holds("Marvel/dune.mkv") || !k.holds("Marvel/Dune.mkv") {
		t.Fatal("a disk that keeps case: two names are two files")
	}
}

// Once a movie leaves the Library its file is loose again and can be tidied.
func TestTidyMovesARemovedMovie(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	own := "Marvel/Dune Part Two (2024).mkv"
	for _, n := range []string{own, "Marvel/Alien (1979).mkv"} {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(n)), n)
	}
	if _, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: &Adoption{FolderName: "Marvel", SharedFolder: true, File: own, Size: 1}}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	for want, state := range map[int]string{1: "active", 2: "removed"} {
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("UPDATE titles SET state = ?", state); return err }); err != nil {
			t.Fatal(err)
		}
		if p, err := PlanTidy(ctx, s.Read(), lf.ID); err != nil || len(p.Moves) != want {
			t.Fatalf("%s: plan %+v %v", state, p.Moves, err)
		}
	}
}
