package importer

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1320: a season folder carrying the show's name is reused after the
// pattern or the title changes.
func TestExistingTitledSeasonFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Breaking Bad (2008)")
	for _, n := range []string{"Breaking Bad Season 01", "Breaking Bad Season 12", "Other Season 2"} {
		if err := os.MkdirAll(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		season      int
		named, want string
	}{
		{1, "Season 1", "Breaking Bad Season 01"},
		{1, "Renamed Show Season 01", "Breaking Bad Season 01"},
		{2, "Season 2", "Season 2"},
	} {
		if got := ExistingSeasonFolder(dir, c.season, c.named); got != c.want {
			t.Errorf("season %d %q: got %q, want %q", c.season, c.named, got, c.want)
		}
	}
}

// #1320: an import names a new season folder with the show's name, and a
// second import of the same season finds it again.
func TestEpisodePathTitledSeason(t *testing.T) {
	lib := t.TempDir()
	ns := mediafiles.NamingDefaults()
	ns.SeasonFolderPattern = "{title} Season {season_padded}"
	tg := ShowTarget{LibraryPath: lib, FolderName: "Breaking Bad (2008)", Naming: &ns}
	tg.Show.Name, tg.Show.Year = "Breaking Bad", 2008
	e := Episode{}
	e.Ref.Season, e.Ref.Episode = 1, 2
	rel := "Breaking.Bad.S01E02.1080p.WEB-DL.x264-GRP"
	p := tg.episodePath(releasename.Parse(rel, releasename.Hints{Show: true}), rel+".mkv", []Episode{e})
	if want := "Breaking Bad (2008)/Breaking Bad Season 01/"; !strings.HasPrefix(p, want) {
		t.Fatalf("first import: %q, want under %q", p, want)
	}
	if err := os.MkdirAll(filepath.Join(lib, filepath.FromSlash(path.Dir(p))), 0o755); err != nil {
		t.Fatal(err)
	}
	ns.SeasonFolderPattern = "Season {season}" // the pattern changes later
	if p2 := tg.episodePath(releasename.Parse(rel, releasename.Hints{Show: true}), rel+".mkv", []Episode{e}); path.Dir(p2) != path.Dir(p) {
		t.Fatalf("second import split the season: %q vs %q", p2, p)
	}
}
