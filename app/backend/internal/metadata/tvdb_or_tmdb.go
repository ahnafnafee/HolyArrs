package metadata

import (
	"context"
	"errors"
)

// TVDBOrTMDB is TheTVDB as a show details source that still answers with
// no key of the owner's own. Sonarr needs no key to find or add a show, so
// a saved TVDB choice must not hide every show: when TVDB has no
// working key (none set, or refused), TMDB answers. Its shows say they came
// from TMDB, so a show added this way keeps TMDB for its refreshes. When
// TMDB cannot answer (down, off), TVDB's own error stays.
type TVDBOrTMDB struct {
	TVDB, TMDB ShowProvider
}

func (s TVDBOrTMDB) SearchShows(ctx context.Context, query string) ([]Show, error) {
	shows, err := s.TVDB.SearchShows(ctx, query)
	if !errors.Is(err, ErrNoTVDBKey) || s.TMDB == nil {
		return shows, err
	}
	other, e := s.TMDB.SearchShows(ctx, query)
	if e == nil || errors.Is(e, ErrShowNotFound) {
		return other, e
	}
	return shows, err
}

func (s TVDBOrTMDB) Show(ctx context.Context, id string) (Show, error) {
	sh, err := s.TVDB.Show(ctx, id)
	if !errors.Is(err, ErrNoTVDBKey) || s.TMDB == nil {
		return sh, err
	}
	other, e := s.TMDB.Show(ctx, id)
	if e == nil || errors.Is(e, ErrShowNotFound) {
		return other, e // "not found" lets a lookup try the show's other ids
	}
	return sh, err
}
