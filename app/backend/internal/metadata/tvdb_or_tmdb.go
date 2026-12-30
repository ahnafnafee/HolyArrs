package metadata

import (
	"context"
	"errors"
)

// TVDBOrTMDB is TheTVDB as a show details source that still answers with
// no key of the owner's own. Sonarr needs no key to find or add a show, so
// a saved TVDB choice must not hide every show: the owner's own key answers
// first; without one, the metadata server's TVDB (Hosted); when neither can
// (no key there either, another mode, an id that is not TVDB's), TMDB
// answers. Its shows say they came from TMDB, so a show added this way keeps
// TMDB for its refreshes. When TMDB cannot answer (down, off), TVDB's own
// error stays.
type TVDBOrTMDB struct {
	TVDB, Hosted, TMDB ShowProvider
}

// noTVDB says err leaves the lookup to the next source.
func noTVDB(err error) bool { return errors.Is(err, ErrNoTVDBKey) || errors.Is(err, errTVDBServerOff) }

func (s TVDBOrTMDB) SearchShows(ctx context.Context, query string) ([]Show, error) {
	shows, err := s.TVDB.SearchShows(ctx, query)
	if errors.Is(err, ErrNoTVDBKey) && s.Hosted != nil {
		shows, err = s.Hosted.SearchShows(ctx, query)
	}
	if !noTVDB(err) || s.TMDB == nil {
		return shows, tvdbErr(err)
	}
	other, e := s.TMDB.SearchShows(ctx, query)
	if e == nil || errors.Is(e, ErrShowNotFound) {
		return other, e
	}
	return shows, tvdbErr(err)
}

func (s TVDBOrTMDB) Show(ctx context.Context, id string) (Show, error) {
	sh, err := s.TVDB.Show(ctx, id)
	if errors.Is(err, ErrNoTVDBKey) && s.Hosted != nil {
		sh, err = s.Hosted.Show(ctx, id)
	}
	if !noTVDB(err) || s.TMDB == nil {
		return sh, tvdbErr(err)
	}
	other, e := s.TMDB.Show(ctx, id)
	if e == nil || errors.Is(e, ErrShowNotFound) {
		return other, e // "not found" lets a lookup try the show's other ids
	}
	return sh, tvdbErr(err)
}

// ShowSummary is Show for a search result, in one request when the metadata
// server answers.
func (s TVDBOrTMDB) ShowSummary(ctx context.Context, id string) (Show, error) {
	sh, err := s.TVDB.Show(ctx, id)
	if f, ok := s.Hosted.(interface {
		ShowSummary(context.Context, string) (Show, error)
	}); ok && errors.Is(err, ErrNoTVDBKey) {
		sh, err = f.ShowSummary(ctx, id)
	}
	return sh, tvdbErr(err)
}

// tvdbErr keeps the no-key answer callers know when the server had none
// either.
func tvdbErr(err error) error {
	if errors.Is(err, errTVDBServerOff) {
		return ErrNoTVDBKey
	}
	return err
}
