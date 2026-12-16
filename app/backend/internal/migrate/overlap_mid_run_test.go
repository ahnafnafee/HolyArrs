package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// A title added while the import runs (a watchlist sync, downloads
// auto-add) is in the Library with no files. The import links the old
// app's files to it instead of skipping it, so it is not searched again.
func TestImportLinksFilesOfTitleAddedMidRun(t *testing.T) {
	for _, folder := range []string{"", "The Matrix"} {
		t.Run("folder="+folder, func(t *testing.T) {
			l := newMoveLab(t)
			ctx := context.Background()
			by := domain.Actor{Kind: "user", ID: 1}
			lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: l.movies, Kind: "movie"}, nil, by)
			if err != nil {
				t.Fatal(err)
			}
			opts := library.AddOptions{LibraryFolderID: lf.ID, WhyAdded: "list"}
			if folder != "" {
				opts.Adopt = &library.Adoption{FolderName: folder}
			}
			m := l.mv.Library.Metadata.(*metadata.Static).Movies[0]
			id, _, err := l.mv.Library.Add(ctx, m, opts, by)
			if err != nil {
				t.Fatal(err)
			}
			if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.state = 'present'", id); n != 0 {
				t.Fatalf("%d files before the import", n)
			}
			mv := l.move(t, Choices{})
			if mv.State != "done" {
				t.Fatalf("move %+v", mv)
			}
			got := lineOf(t, mv.Report, "title:movie:tmdb:603")
			if got.Result != ResAdopted || !strings.Contains(got.Detail, "The Matrix (1999)") {
				t.Fatalf("line %+v", got)
			}
			if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.state = 'present' AND f.role = 'main'", id); n != 1 {
				t.Fatalf("%d present files after the import, want the old app's one", n)
			}
			if n := l.count(t, "SELECT count(*) FROM titles WHERE state != 'removed'"); n != 1 {
				t.Fatalf("%d titles", n)
			}
		})
	}
}

// A title that already has its own file keeps it: the import never points
// it at the old app's folder.
func TestImportLeavesTitleWithOwnFile(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	by := domain.Actor{Kind: "user", ID: 1}
	lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: l.movies, Kind: "movie"}, nil, by)
	if err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(l.movies, "Matrix Mine", "Matrix.mkv")
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := l.mv.Library.Metadata.(*metadata.Static).Movies[0]
	id, _, err := l.mv.Library.Add(ctx, m, library.AddOptions{LibraryFolderID: lf.ID, WhyAdded: "list", Adopt: &library.Adoption{FolderName: "Matrix Mine"}}, by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.mv.Library.RescanTitle(ctx, id, by); err != nil {
		t.Fatal(err)
	}
	if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.state = 'present'", id); n != 1 {
		t.Fatalf("%d own files before the import", n)
	}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, "title:movie:tmdb:603"); got.Result != ResAlready {
		t.Fatalf("line %+v", got)
	}
	if n := l.count(t, "SELECT count(*) FROM versions WHERE title_id = ? AND folder_name = 'Matrix Mine'", id); n != 1 {
		t.Fatal("the title's own folder changed")
	}
}

// The same for a show: a list sync added it with no episodes on disk; the
// import links the old app's episode files to it.
func TestImportLinksShowAddedMidRun(t *testing.T) {
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	right.Episodes = []metadata.Episode{{Season: 1, Number: 1, AirDate: &aired, AirDay: "2022-09-01"}, {Season: 1, Number: 2, AirDate: &aired, AirDay: "2022-09-01"}}
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, cunkFiles...)
	tv := filepath.FromSlash(l.rules[len(l.rules)-1].To)
	ctx := context.Background()
	by := domain.Actor{Kind: "user", ID: 1}
	lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: tv, Kind: "show"}, nil, by)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := shows.New(l.mv.Library).AddShow(ctx, "tmdb:211", shows.ShowAddOptions{LibraryFolderID: lf.ID, WhyAdded: "list", Seasons: library.SeasonsAll,
		Adopt: &shows.ShowAdoption{FolderName: "Cunk on Earth (2022)", LibraryPath: tv}}, by)
	if err != nil {
		t.Fatal(err)
	}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, cunkKey); got.Result != ResAdopted || !strings.Contains(got.Detail, "Cunk on Earth") {
		t.Fatalf("line %+v", got)
	}
	if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.state = 'present' AND f.role = 'main'", id); n != 2 {
		t.Fatalf("%d episode files linked, want 2", n)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'show' AND state != 'removed'"); n != 1 {
		t.Fatalf("%d shows", n)
	}
}

// Auto-add or a request put the title in another Library folder (another
// drive): with no files there, it is pointed at the old app's folder; the
// empty folder elsewhere is left alone.
func TestImportLinksTitleAddedToOtherLibraryFolder(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	by := domain.Actor{Kind: "user", ID: 1}
	if _, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: l.movies, Kind: "movie"}, nil, by); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "requests")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	lf2, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: other, Kind: "movie"}, nil, by)
	if err != nil {
		t.Fatal(err)
	}
	m := l.mv.Library.Metadata.(*metadata.Static).Movies[0]
	id, _, err := l.mv.Library.Add(ctx, m, library.AddOptions{LibraryFolderID: lf2.ID, WhyAdded: "ask"}, by)
	if err != nil {
		t.Fatal(err)
	}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, "title:movie:tmdb:603"); got.Result != ResAdopted {
		t.Fatalf("line %+v", got)
	}
	if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.state = 'present' AND f.role = 'main'", id); n != 1 {
		t.Fatalf("%d present files, want the old app's one", n)
	}
	if n := l.count(t, "SELECT count(*) FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id WHERE v.title_id = ? AND lf.path = ?", id, filepath.Clean(l.movies)); n != 1 {
		t.Fatal("the Version is not in the old app's Library folder")
	}
}
