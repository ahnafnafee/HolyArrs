package library

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sized makes a file that reads as n bytes without writing them.
func sized(t *testing.T, p string, n int64) {
	t.Helper()
	writeFile(t, p, "")
	if err := os.Truncate(p, n); err != nil {
		t.Fatal(err)
	}
}

func paths(vids []AdoptVideo) string {
	out := []string{}
	for _, v := range vids {
		out = append(out, v.Path)
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// A movie folder gives the title's own words: "sample" in them is no mark,
// and a clip beside the movie still is one.
func TestMovieFolderNamedSample(t *testing.T) {
	for _, c := range []struct{ folder, file, want string }{
		{"Free Sample (2012)", "Free Sample (2012).mkv", "yes"},
		{"Free Sample (2012) {tmdb-1}", "Free.Sample.2012.1080p.BluRay.x264-GRP.mkv", "yes"},
		{"F/Free Sample (2012)", "Free Sample (2012) - 1080p.mkv", "yes"},
		{"Sample Truck, The (2012)", "The.Sample.Truck.2012.1080p.mkv", "yes"},
		{"Free Sample, The (2012)", "Free Sample, The (2012) 1080p.mkv", "yes"},
		{"The Free Sample (2012)", "Free.Sample.2012.1080p.mkv", "yes"},
		{"Free Sample {tmdb-456}", "Free Sample.mkv", "yes"},
		{"Sample, The (2025)", "Sample, The (2025) Bluray-1080p.mkv", "yes"},
		{"Muestra gratis (2012)", "free.sample.2012.1080p-sample.mkv", ""},
		{"Free Sample (2012)", "Free.Sample.2012.1080p.BluRay.x264-GRP-sample.mkv", ""},
		{"Free Sample (2012)", "sample-free.sample.2012.mkv", ""},
		{"Free Sample (2012)", "Free Sample (2012) sample.mkv", ""},
		{"Free Sample (2012)", "grp-fs-sample.mkv", ""},
		{"Free Sample (2012)", "Sample/Free Sample (2012).mkv", ""},
		{"Heat (1995)", "heat.1995.sample.mkv", ""},
		{"Heat (1995)", "sample-heat.1995.1080p.mkv", ""},
		{"Sample (2019)", "Sample (2019).mkv", "yes"},
		{"Sample (2019)", "sample.mkv", ""},
	} {
		lib := t.TempDir()
		sized(t, filepath.Join(lib, filepath.FromSlash(c.folder), filepath.FromSlash(c.file)), 2<<30)
		if got := len(listVideos(lib, c.folder)) == 1; got != (c.want != "") {
			t.Errorf("%s/%s: listed %v", c.folder, c.file, got)
		}
		if strings.Contains(c.file, "/") {
			continue
		}
		if _, got := NamedMovieVideo(lib, c.folder, c.file); got != (c.want != "") {
			t.Errorf("%s/%s: taken from the old app %v", c.folder, c.file, got)
		}
	}
}

// A movie kept as a loose file has only its own name to go by: a title before
// a year, in a file of a real size.
func TestLooseMovieNamedSample(t *testing.T) {
	for _, c := range []struct {
		file string
		size int64
		want bool
	}{
		{"Free Sample (2012).mkv", 2 << 30, true},
		{"Free.Sample.2012.1080p.BluRay.x264-GRP.mkv", 2 << 30, true},
		{"Free Sample (2012).mkv", mediafiles.SampleBelow - 1, false},
		{"Free.Sample.2012.1080p-sample.mkv", 2 << 30, false},
		{"Heat (1995) sample.mkv", 2 << 30, false},
		{"Free Sample, The (2012).mkv", 2 << 30, true},
		{"Sample People (2000).mkv", 2 << 30, true},
		{"Sample.People.2000.1080p.BluRay.x264-GRP.mkv", 2 << 30, true},
		{"Sample (2019).mkv", 2 << 30, true},
		{"sample-heat.1995.1080p.mkv", 2 << 30, false},
		{"heat-sample.mkv", 2 << 30, false},
	} {
		lib := t.TempDir()
		sized(t, filepath.Join(lib, c.file), c.size)
		ents, _ := os.ReadDir(lib)
		if got := len(looseGroups(lib, ents)) == 1; got != c.want {
			t.Errorf("loose %s (%d): offered %v", c.file, c.size, got)
		}
		if got := len(letterMovies("F", ents)) == 1; got != c.want {
			t.Errorf("letter folder %s (%d): offered %v", c.file, c.size, got)
		}
		sized(t, filepath.Join(lib, "Heat (1995).mkv"), 2<<30)
		ents, _ = os.ReadDir(lib)
		if got := len(collectionEntries(ents, false)) == 2; got != c.want {
			t.Errorf("collection %s (%d): offered %v", c.file, c.size, got)
		}
	}
}

// A big clip called like a movie with the word added is no movie of its own, in
// the movie's folder (with or without the movie) and beside it as a loose file.
func TestBigClipOfAnotherMovie(t *testing.T) {
	for _, clip := range []string{"Heat.Sample.1995.2160p.mkv", "sample.heat.1995.2160p.mkv", "Sample Heat (1995).mkv", "sample-heat.1995.2160p.mkv"} {
		lib := t.TempDir()
		dir := filepath.Join(lib, "Heat (1995)")
		sized(t, filepath.Join(dir, clip), 200<<20)
		if got := paths(listVideos(lib, "Heat (1995)")); got != "" {
			t.Errorf("listed %s", got)
		}
		if _, ok := NamedMovieVideo(lib, "Heat (1995)", clip); ok {
			t.Errorf("%s taken from the old app", clip)
		}
		sized(t, filepath.Join(dir, "Heat (1995).mkv"), 2<<30)
		if got := collectionFiles(dir); len(got) != 0 {
			t.Errorf("read as several movies: %v", got)
		}
		ents, _ := os.ReadDir(dir)
		if got := looseGroups(dir, ents); len(got) != 1 {
			t.Errorf("loose: offered %v", got)
		}
		if got := letterMovies("H", ents); len(got) != 1 {
			t.Errorf("letter folder: offered %v", got)
		}
	}
	// Another year is another movie.
	lib := t.TempDir()
	sized(t, filepath.Join(lib, "Blood (2005).mkv"), 2<<30)
	sized(t, filepath.Join(lib, "Blood Sample (2010).mkv"), 2<<30)
	ents, _ := os.ReadDir(lib)
	if got := looseGroups(lib, ents); len(got) != 2 {
		t.Errorf("two movies: offered %v", got)
	}
}

// A followed link counts with the size of the file it leads to.
func TestLooseLinkNamedSample(t *testing.T) {
	old := importer.FollowLinks
	defer func() { importer.FollowLinks = old }()
	importer.FollowLinks = true
	lib, far := t.TempDir(), filepath.Join(t.TempDir(), "movie.mkv")
	sized(t, far, 2<<30)
	if err := os.Symlink(far, filepath.Join(lib, "Free Sample (2012).mkv")); err != nil {
		t.Skip(err)
	}
	ents, _ := os.ReadDir(lib)
	if len(looseGroups(lib, ents)) != 1 {
		t.Error("the linked movie is not offered")
	}
}

// A folder in another language does not name the title, so the title's own
// names decide: its movie is found, and a big clip of another title is not.
func TestFolderInAnotherLanguage(t *testing.T) {
	for _, c := range []struct {
		title, folder, file string
		found               int
	}{
		{"Free Sample", "Muestra gratis (2012)", "Free.Sample.2012.1080p.BluRay.mkv", 1},
		{"Free Sample", "Muestra gratis (2012)", "Free.Sample.2012.1080p.BluRay-sample.mkv", 0},
		{"Heat", "Fuego contra fuego (1995)", "Heat.Sample.1995.2160p.mkv", 0},
	} {
		svc, s, lf, id := renameWorld(t)
		runSQL(t, s, "UPDATE titles SET name = ? WHERE id = ?", c.title, id)
		runSQL(t, s, "UPDATE versions SET folder_name = ? WHERE title_id = ?", c.folder, id)
		sized(t, filepath.Join(lf.Path, c.folder, c.file), 200<<20)
		if r, err := svc.RescanTitle(context.Background(), id, domain.System); err != nil || r.Found != c.found {
			t.Errorf("%s/%s: %+v %v, want %d found", c.folder, c.file, r, err, c.found)
		}
		if _, ok := RecordedMovieVideo(lf.Path, c.folder, c.file, c.title); ok != (c.found == 1) {
			t.Errorf("%s/%s: taken from the old app %v", c.folder, c.file, ok)
		}
	}
}

// The movie's own file, put back under another name, is found again.
func TestRescanFindsAMovieNamedSample(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	putFile(t, s, lf, id, "Free Sample (2012)/Free Sample (2012).mkv", "Free.Sample.2012.1080p-X", "imported")
	runSQL(t, s, "UPDATE versions SET folder_name = 'Free Sample (2012)' WHERE title_id = ?", id)
	knownFileIn(t, s, lf, "Heat/Heat 1080p.mkv")
	dir := filepath.Join(lf.Path, "Free Sample (2012)")
	if err := os.Rename(filepath.Join(dir, "Free Sample (2012).mkv"), filepath.Join(dir, "Free Sample (2012) 1080p.mkv")); err != nil {
		t.Fatal(err)
	}
	r, err := svc.RescanTitle(ctx, id, domain.System)
	if err != nil || r.Missing != 1 || r.Found != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}
