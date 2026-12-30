package library

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// tidyPairs is every file a plan moves, as "from -> to", sorted.
func tidyPairs(p TidyPlan) []string {
	out := []string{}
	for _, m := range p.Moves {
		out = append(out, m.From+" -> "+m.To)
		for _, f := range m.Files {
			out = append(out, f.From+" -> "+f.To)
		}
	}
	slices.Sort(out)
	return out
}

// "Sample" in a movie's own title is no mark: the movie still gets its folder,
// and only the real clips stay clips beside their movie.
func TestTidyMovesAMovieNamedSample(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	sized(t, filepath.Join(lf.Path, "Free Sample (2012).mkv"), 2<<30)
	sized(t, filepath.Join(lf.Path, "Heat (1995).mkv"), 2<<30)
	writeFile(t, filepath.Join(lf.Path, "Free Sample (2012)-sample.mkv"), "clip")
	writeFile(t, filepath.Join(lf.Path, "Heat.1995.sample.1080p.mkv"), "clip")
	want := []string{
		"Free Sample (2012)-sample.mkv -> Free Sample (2012)/Free Sample (2012)-sample.mkv",
		"Free Sample (2012).mkv -> Free Sample (2012)/Free Sample (2012).mkv",
		"Heat (1995).mkv -> Heat (1995)/Heat (1995).mkv",
		"Heat.1995.sample.1080p.mkv -> Heat (1995)/Heat.1995.sample.1080p.mkv",
	}
	p, err := PlanTidy(ctx, s.Read(), lf.ID)
	if got := tidyPairs(p); err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %v\n%s", err, strings.Join(got, "\n"))
	}
	if res, err := ApplyTidy(ctx, s, lf.ID, p.Hash, domain.System); err != nil || res.Moved != 4 || len(res.Failed) != 0 {
		t.Fatalf("apply %+v %v", res, err)
	}
	if res, err := UndoTidy(ctx, s, lf.ID, domain.System); err != nil || res.Moved != 4 || len(res.Failed) != 0 {
		t.Fatalf("undo %+v %v", res, err)
	}
}

// The count on the import page leaves out trailers and clips, and a genre folder
// is read as before: trailers beside movie folders never make it one movie.
func TestLooseMovieCountLeavesOutExtras(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		count int
		out   string
	}{
		{"a title with sample", []string{"Heat (1995).mkv", "Free Sample (2012).mkv"}, 2, ""},
		{"another movie's trailer", []string{"Heat (1995).mkv", "Alien (1979)-trailer.mkv"}, 1, ""},
		{"a clip", []string{"Heat (1995).mkv", "Heat.Sample.1995.mkv"}, 1, ""},
		{"trailers beside movie folders", []string{"Heat (1995)-trailer.mp4", "Alien (1979)-trailer.mp4",
			"Heat (1995)/Heat (1995).mkv", "Alien (1979)/Alien (1979).mkv"}, 0, "Action/Alien (1979),Action/Heat (1995)"},
	} {
		lib := t.TempDir()
		for _, f := range c.files {
			sized(t, filepath.Join(lib, "Action", filepath.FromSlash(f)), 2<<30)
		}
		if got := LooseMovieCount(lib, []string{"Action"}, tidyKept{}); got != c.count {
			t.Errorf("%s: %d loose movies, want %d", c.name, got, c.count)
		}
		ents, err := os.ReadDir(lib)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(movieFolders(lib, ents), ","); got != c.out {
			t.Errorf("%s: movie folders %q, want %q", c.name, got, c.out)
		}
	}
}

// An extra goes only with the movie of its own title and year, however the
// name is written. One without its movie stays, and the preview says so.
func TestTidyMatchesExtrasByMovie(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	for _, f := range []string{
		"Action/Dune (1984).mkv", "Action/Dune (2021)-trailer.mp4", "Action/DUNE.1984.TRAILER.mp4",
		"Action/Ame\u0301lie (2001).mkv", "Action/Am\u00e9lie (2001)-trailer.mp4", "Action/trailer.mp4",
		"Action/Heat (1995).mkv", "Action/Heat (1995)-trailer.mp4", "Action/Heat (1995)/Heat (1995).mkv",
	} {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(f)), f)
	}
	p, err := PlanTidy(context.Background(), s.Read(), lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Action/Ame\u0301lie (2001).mkv -> Action/Ame\u0301lie (2001)/Ame\u0301lie (2001).mkv",
		"Action/Am\u00e9lie (2001)-trailer.mp4 -> Action/Ame\u0301lie (2001)/Am\u00e9lie (2001)-trailer.mp4",
		"Action/DUNE.1984.TRAILER.mp4 -> Action/Dune (1984)/DUNE.1984.TRAILER.mp4",
		"Action/Dune (1984).mkv -> Action/Dune (1984)/Dune (1984).mkv",
	}
	if got := tidyPairs(p); !slices.Equal(got, want) {
		t.Errorf("moves\n%s", strings.Join(got, "\n"))
	}
	why := map[string]string{}
	for _, b := range p.Blocked {
		why[b.From] = b.Why
	}
	if len(why) != 2 || why["Action/Dune (2021)-trailer.mp4"] != "no_movie" || why["Action/Heat (1995).mkv"] != "exists" {
		t.Errorf("blocked %v", why)
	}
	if !slices.Equal(p.Unmatched, []string{"Action/trailer.mp4"}) {
		t.Errorf("unmatched %v", p.Unmatched)
	}
}

// What stays is always listed with a reason: an extra whose movie has its folder
// already, a name that ends like an extra after the release's details, and a
// link to a movie with "sample" in its title, as the link itself is small.
func TestTidyListsWhatLooksLikeAnExtra(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	sized(t, filepath.Join(lf.Path, "elsewhere", "movie.bin"), 2<<30)
	for _, f := range []string{"Alien (1979).mkv", "Jaws (1975).mkv", "Heat (1995)/Heat (1995).mkv", "Heat (1995)-trailer.mp4",
		"Speed.1994.1080p.BluRay.x264-SCENE.mkv"} {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(f)), f)
	}
	want := []string{"Heat (1995)-trailer.mp4", "Speed.1994.1080p.BluRay.x264-SCENE.mkv"}
	if os.Symlink(filepath.Join(lf.Path, "elsewhere", "movie.bin"), filepath.Join(lf.Path, "Free Sample (2012).mkv")) == nil {
		want = append([]string{"Free Sample (2012).mkv"}, want...)
	}
	p, err := PlanTidy(context.Background(), s.Read(), lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, b := range p.Blocked {
		if b.Why == "no_movie" && b.Problem != "" {
			got = append(got, b.From)
		}
	}
	if !slices.Equal(got, want) || len(p.Moves) != 2 {
		t.Errorf("listed %v, want %v; moves %v", got, want, tidyPairs(p))
	}
}
