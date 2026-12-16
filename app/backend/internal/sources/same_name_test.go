package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestSameNameFilm(t *testing.T) {
	year := 2026
	ti := mediafiles.Title{Name: "The Beast", Year: &year, SourceIDs: map[string]string{"tmdb": "1185344", "imdb": "tt29256561"}}
	own := metadata.Movie{Name: "The Beast", Year: 2026, IDs: map[string]string{"tmdb": "1185344"}}
	other := metadata.Movie{Name: "Beast", Year: 2026, IDs: map[string]string{"tmdb": "2"}}
	ti.Aliases = []string{"A fenevad"}
	ref := mediafiles.TitleRef{Name: "The Beast", Aliases: []string{"A fenevad"}, Year: year}
	for _, c := range []struct {
		name  string
		it    Item
		films []metadata.Movie
		err   error
		want  releasename.Conf
		none  bool
	}{
		{"Beast.2026.720p.BluRay.DD+5.1.x264.HuN-No1", Item{}, []metadata.Movie{own, other}, nil, releasename.Guess, false},
		{"Beast.2026.720p.BluRay.x264-GRP", Item{}, []metadata.Movie{own}, nil, releasename.Sure, false},
		{"Beast.2026.720p.BluRay.x264-GRP", Item{}, nil, errors.New("down"), releasename.Guess, false},
		{"The.Beast.2026.720p.BluRay.x264-GRP", Item{}, []metadata.Movie{own, other}, nil, releasename.Sure, false},
		{"Beast.2026.720p.BluRay.x264-GRP", Item{IMDb: "29256561"}, []metadata.Movie{own, other}, nil, releasename.Sure, false},
		{"Beast.2026.720p.BluRay.x264-GRP", Item{IMDb: "7708226"}, nil, nil, releasename.Unknown, true},
		{"Beast.2025.720p.BluRay.x264-GRP", Item{}, []metadata.Movie{own, {Name: "Beast", Year: 2025, IDs: map[string]string{"tmdb": "3"}}}, nil, releasename.Guess, false},
		{"Fenevad.2026.720p.BluRay.x264-GRP", Item{}, []metadata.Movie{own, other}, nil, releasename.Sure, false},
	} {
		p := releasename.Parse(c.name, releasename.Hints{})
		s := &Searcher{SearchMovies: func(_ context.Context, _ string, y int) ([]metadata.Movie, error) {
			if y != 0 {
				t.Errorf("lookup asked with year %d; the metadata server answers only name searches", y)
			}
			return c.films, c.err
		}}
		m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{ref})
		got := s.sameNameFilm(context.Background(), map[string]filmLookup{}, ti, c.it, p, m)
		if got.Conf != c.want || (got.Title == nil) != c.none {
			t.Errorf("%s ids %q: conf %v title %v (%s)", c.name, c.it.IMDb, got.Conf, got.Title != nil, got.Detail)
		}
	}
}

func TestMatchTitlePrefersNameAsWritten(t *testing.T) {
	lib := []mediafiles.TitleRef{{ID: 1, Name: "The Beast", Year: 2026}, {ID: 2, Name: "Beast", Year: 2026}}
	for name, id := range map[string]int64{"Beast.2026.720p.BluRay.x264-GRP": 2, "The.Beast.2026.720p.BluRay.x264-GRP": 1} {
		if m := mediafiles.MatchTitle(releasename.Parse(name, releasename.Hints{}), lib); m.Title == nil || m.Title.ID != id {
			t.Errorf("%s: got %+v", name, m.Title)
		}
	}
}

func TestSameNameFilmAliasAsWritten(t *testing.T) {
	year := 2026
	ti := mediafiles.Title{Name: "The Beast", Aliases: []string{"Beast"}, Year: &year, SourceIDs: map[string]string{"tmdb": "1"}}
	asked := false
	s := &Searcher{SearchMovies: func(context.Context, string, int) ([]metadata.Movie, error) { asked = true; return nil, nil }}
	p := releasename.Parse("Beast.2026.1080p.WEB-DL-GRP", releasename.Hints{})
	m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{{Name: "The Beast", Aliases: []string{"Beast"}, Year: year}})
	if got := s.sameNameFilm(context.Background(), map[string]filmLookup{}, ti, Item{}, p, m); got.Conf != releasename.Sure || asked {
		t.Errorf("an alias written as the release is enough: conf %v asked %v", got.Conf, asked)
	}
}
