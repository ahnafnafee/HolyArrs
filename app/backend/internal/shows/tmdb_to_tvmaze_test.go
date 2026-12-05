package shows

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A TMDB id added with TVMaze as the details source, where TVMaze cannot
// look a TVDB or IMDb id up itself (the metadata server's TVMaze reads only
// tvmaze: ids): the show is found there by name, on the ids TMDB gave.
func TestLookupTMDBIDOnTVMazeByName(t *testing.T) {
	cases := []struct {
		name       string
		mazeTVDB   string
		wantSource string
	}{
		{"same ids: the TVMaze show", "121361", "tvmaze"},
		{"another show of that name: the TMDB show stays", "999", "tmdb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmdb, maze := &fakeShows{}, &fakeShows{}
			g := labShow("tmdb", "1399")
			g.Name = "Game of Thrones"
			g.IDs["tvdb"], g.IDs["imdb"] = "121361", "tt0944947"
			tmdb.set(g, "tmdb:1399")
			m := labShow("tvmaze", "82")
			m.Name = "Game of Thrones"
			m.IDs["tvdb"], m.IDs["imdb"] = c.mazeTVDB, "tt0944947"
			if c.mazeTVDB != "121361" {
				delete(m.IDs, "imdb")
			}
			maze.set(m, "tvmaze:82") // no tvdb: or imdb: keys, as on a normal install
			svc := New(&library.Service{Store: open(t), Queue: jobs.New(open(t), jobs.Options{}), Now: func() time.Time { return now },
				Shows: metadata.ShowSources{"tmdb": tmdb, "tvmaze": maze, "tvdb": &fakeShows{err: metadata.ErrNoTVDBKey}}})
			sh, err := svc.LookupShow(context.Background(), "tmdb:1399", "tvmaze")
			if err != nil || sh.Source != c.wantSource {
				t.Fatalf("lookup %q %v", sh.Source, err)
			}
		})
	}
}
