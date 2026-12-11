package migrate

import (
	"path/filepath"
	"testing"
)

const (
	mainAddr = "http://radarr:7878"
	uhdAddr  = "http://radarr4k:7878"
)

// samePathLab: both Radarrs call their folder /movies (#1257). The 1080p
// app's /movies is l.movies here; the 4K app's own /movies is mounted
// here as fourKLib, which the owner has not told the import about.
func samePathLab(t *testing.T) (*moveLab, string, string) {
	t.Helper()
	l, fourKFile, fourKLib := fourKLabWith(t, false, "", "The.Matrix.1999.2160p.mkv", "The Matrix (1999)",
		func(s *Snapshot) { s.Address = mainAddr },
		func(s *Snapshot) {
			s.Address = uhdAddr
			s.Folders = []Folder{{Path: "/movies"}}
			s.Titles[0].Path = "/movies/The Matrix (1999)"
		})
	l.rules = l.rules[:1] // only /movies -> l.movies
	return l, fourKFile, fourKLib
}

func TestMapPathRuleForOneApp(t *testing.T) {
	rules := []PathRule{{From: "/movies", To: "/data/movies"}, {From: "/movies", To: "/data/movies4k", App: "HTTP://Radarr4k:7878/"}}
	for _, c := range []struct{ app, want string }{{"", "/data/movies/A"}, {mainAddr, "/data/movies/A"}, {uhdAddr, "/data/movies4k/A"}} {
		if got, _ := mapPathFor(rules, c.app, "/movies/A"); got != c.want {
			t.Fatalf("app %q: got %s, want %s", c.app, got, c.want)
		}
	}
	// A longer rule for all apps still wins over a shorter one for the app.
	rules = append(rules, PathRule{From: "/movies/A", To: "/x"})
	if got, _ := mapPathFor(rules, uhdAddr, "/movies/A/f"); got != "/x/f" {
		t.Fatalf("got %s", got)
	}
}

// The 4K app's recorded file is found in another folder this server
// sees: that folder is suggested for the 4K app alone.
func TestFourKRulesFindTheFourKAppsFolder(t *testing.T) {
	l, _, fourKLib := samePathLab(t)
	p := l.plan(t)
	got := fourKRules(p, []string{filepath.ToSlash(l.movies), filepath.ToSlash(fourKLib)})
	want := PathRule{From: "/movies", To: filepath.ToSlash(filepath.Clean(fourKLib)), App: uhdAddr}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Nothing is suggested where the file is not found anywhere else.
	if got := fourKRules(p, []string{filepath.ToSlash(l.movies)}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	// Two other folders holding it: no guess.
	twin := filepath.Join(t.TempDir(), "copy")
	writeVideo(t, filepath.Join(twin, "The Matrix (1999)", "The.Matrix.1999.2160p.mkv"), "x")
	if got := fourKRules(p, []string{filepath.ToSlash(fourKLib), filepath.ToSlash(twin)}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// A 4K app whose files really are where its root folder leads gets no
// suggestion.
func TestFourKRulesLeaveARightFolder(t *testing.T) {
	l, _, fourKLib := fourKLab(t, false)
	if got := fourKRules(l.plan(t), []string{filepath.ToSlash(l.movies), filepath.ToSlash(fourKLib)}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// With the suggested rule, the move brings both copies from their own
// folders: the 1080p file in the main Version, the 2160p file in the 4K
// Version, and the 4K app's folder as its own Library folder.
func TestMoveSamePathFourKWithRuleForTheApp(t *testing.T) {
	l, _, fourKLib := samePathLab(t)
	l.rules = append(l.rules, fourKRules(l.plan(t), []string{filepath.ToSlash(l.movies), filepath.ToSlash(fourKLib)})...)
	if len(l.rules) != 2 {
		t.Fatalf("rules %+v", l.rules)
	}
	mv := l.move(t, Choices{PathRules: l.rules})
	if mv.Report == nil {
		t.Fatalf("move %+v", mv)
	}
	line := lineOf(t, mv.Report, "title:movie:tmdb:603")
	if got := versionFiles(t, l, true); len(got) != 1 || got[0] != "The Matrix (1999)/The.Matrix.1999.2160p.mkv" {
		t.Fatalf("4K Version %v; line %+v", got, line)
	}
	if got := versionFiles(t, l, false); len(got) != 1 || got[0] != "The Matrix (1999)/The.Matrix.1999.1080p.mkv" {
		t.Fatalf("main Version %v; line %+v", got, line)
	}
	var lib string
	if err := l.st.Read().QueryRow("SELECT lf.path FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id WHERE v.four_k = 1").Scan(&lib); err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(lib) != filepath.Clean(fourKLib) {
		t.Fatalf("4K Version in %s, want %s", lib, fourKLib)
	}
}
