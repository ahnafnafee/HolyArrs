package migrate

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// awayProvider answers one TMDB id with an outage instead of "no such movie".
type awayProvider struct {
	metadata.Provider
	id string
}

func (a awayProvider) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if id == "tmdb:"+a.id {
		return metadata.Movie{}, errors.New("the metadata server is away")
	}
	return a.Provider.Movie(ctx, id)
}

// TMDB removes movies and merges duplicates while the old app keeps the id
// it saw. A movie TMDB merged is found by its IMDb id; one TMDB dropped is
// left behind with the reason, not failed (a failed line keeps the old apps'
// keys for good); one that could not be asked about at all still fails, since
// it may be there once the server answers.
func TestMoveMovieTMDBNoLongerKnows(t *testing.T) {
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
	l.mv.Library.Metadata = awayProvider{id: "7004", Provider: &metadata.Static{Movies: []metadata.Movie{
		{Name: "The Matrix", Year: 1999, IDs: map[string]string{"tmdb": "603", "imdb": "tt0133093"}},
		{Name: "Merged", Year: 2010, IDs: map[string]string{"tmdb": "7222", "imdb": "tt7002"}},
	}}}
	mv := l.move(t, Choices{})

	for _, c := range []struct {
		key, result, detail string
	}{
		{"title:movie:tmdb:7001", ResSkipped, "TMDB has no movie with id 7001 or IMDb id tt7001"},
		{"title:movie:tmdb:7003", ResSkipped, "TMDB has no movie with id 7003 any more"},
		{"title:movie:tmdb:7002", ResCreated, ""},
		{"title:movie:tmdb:7004", ResFailed, "the metadata server is away"},
	} {
		got := lineOf(t, mv.Report, c.key)
		if got.Result != c.result || !strings.Contains(got.Detail, c.detail) {
			t.Errorf("%s: %s %q, want %s %q", c.key, got.Result, got.Detail, c.result, c.detail)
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
}
