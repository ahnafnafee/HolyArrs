package metadata

import (
	"context"
	"errors"
	"testing"
)

type oneShow struct {
	sh  Show
	err error
}

func (o oneShow) SearchShows(context.Context, string) ([]Show, error) {
	if o.err != nil {
		return nil, o.err
	}
	return []Show{o.sh}, nil
}
func (o oneShow) Show(context.Context, string) (Show, error) { return o.sh, o.err }

func TestTVDBOrTMDB(t *testing.T) {
	ctx := context.Background()
	tmdb := oneShow{sh: Show{Source: "tmdb", Name: "Strike"}}
	down := errors.New("TVDB is down")
	for _, tc := range []struct {
		name    string
		tvdb    ShowProvider
		tmdb    ShowProvider
		want    string
		wantErr error
	}{
		{"no key: TMDB answers", &TVDB{}, tmdb, "tmdb", nil},
		{"key refused: TMDB answers", oneShow{err: ErrTVDBRefused}, tmdb, "tmdb", nil},
		{"a working key: TVDB answers", oneShow{sh: Show{Source: "tvdb", Name: "Strike"}}, tmdb, "tvdb", nil},
		{"TVDB down: its error stays", oneShow{err: down}, tmdb, "", down},
		{"TMDB has nothing: not found, so other ids are tried", &TVDB{}, oneShow{err: ErrShowNotFound}, "", ErrShowNotFound},
		{"TMDB down: TVDB's error stays", &TVDB{}, oneShow{err: down}, "", ErrNoTVDBKey},
		{"no TMDB: TVDB's error stays", &TVDB{}, nil, "", ErrNoTVDBKey},
	} {
		s := TVDBOrTMDB{TVDB: tc.tvdb, TMDB: tc.tmdb}
		sh, err := s.Show(ctx, "tvdb:319742")
		if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && sh.Source != tc.want) {
			t.Errorf("%s: Show = %+v, %v", tc.name, sh, err)
		}
		list, err := s.SearchShows(ctx, "Strike")
		if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && (len(list) != 1 || list[0].Source != tc.want)) {
			t.Errorf("%s: SearchShows = %+v, %v", tc.name, list, err)
		}
	}
}
