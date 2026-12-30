package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A movie whose folder holds files goes through Adopt, which answers a movie
// TMDB no longer knows as text. It must be told apart before that, as for a
// movie with no files: a merged one is found by its IMDb id and adopted under
// TMDB's id, a dropped one is left behind with the reason, and one that could
// not be asked about still fails.
func TestMoveMovieWithFilesTMDBNoLongerKnows(t *testing.T) {
	movie := func(tmdb, imdb, name string) Title {
		ids := map[string]string{"tmdb": tmdb}
		if imdb != "" {
			ids["imdb"] = imdb
		}
		return Title{SourceID: 1, Kind: "movie", Name: name, Year: 2010, IDs: ids, Path: "/movies/" + name + " (2010)", Monitored: true, ProfileID: 2}
	}
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Titles = append(radarr.Titles,
			movie("7001", "tt7001", "Dropped"),
			movie("7002", "tt7002", "Merged"),
			movie("7003", "", "Dropped Too"),
			movie("7004", "tt7004", "Away"),
		)
	})
	for _, name := range []string{"Dropped", "Merged", "Dropped Too", "Away"} {
		f := filepath.Join(l.movies, name+" (2010)", name+".2010.1080p.mkv")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("not really a movie"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l.mv.Library.Metadata = awayProvider{id: "7004", Provider: &metadata.Static{Movies: []metadata.Movie{
		{Name: "The Matrix", Year: 1999, IDs: map[string]string{"tmdb": "603", "imdb": "tt0133093"}},
		{Name: "Merged", Year: 2010, IDs: map[string]string{"tmdb": "7222", "imdb": "tt7002"}},
	}}}
	mv := l.move(t, Choices{})

	for _, c := range []struct {
		key     string
		results []string
		detail  string
	}{
		{"title:movie:tmdb:7001", []string{ResSkipped}, "TMDB has no movie with id 7001 or IMDb id tt7001"},
		{"title:movie:tmdb:7003", []string{ResSkipped}, "TMDB has no movie with id 7003 any more"},
		{"title:movie:tmdb:7002", []string{ResAdopted}, ""},
		{"title:movie:tmdb:7004", []string{ResFailed}, "the metadata server is away"},
	} {
		got := lineOf(t, mv.Report, c.key)
		if !containsResult(c.results, got.Result) || !strings.Contains(got.Detail, c.detail) {
			t.Errorf("%s: %s %q, want %v %q", c.key, got.Result, got.Detail, c.results, c.detail)
		}
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') = '7222'"); n != 1 {
		t.Errorf("the merged movie is in the Library %d times, want once under TMDB's id", n)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE name IN ('Dropped', 'Dropped Too')"); n != 0 {
		t.Errorf("%d movies TMDB dropped were added", n)
	}
	var left []string
	for _, n := range mv.Report.NotMoved {
		if n.Group == GroupTitles {
			left = append(left, n.What)
		}
	}
	if len(left) != 2 {
		t.Errorf("not moved titles %v, want the two dropped movies", left)
	}
	for _, name := range []string{"Dropped", "Dropped Too"} {
		if _, err := os.Stat(filepath.Join(l.movies, name+" (2010)", name+".2010.1080p.mkv")); err != nil {
			t.Errorf("the files of %s were touched: %v", name, err)
		}
	}
}

func containsResult(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}
