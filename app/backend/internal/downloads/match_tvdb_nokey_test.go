package downloads

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type nameShows []metadata.Show

func (n nameShows) SearchShows(context.Context, string) ([]metadata.Show, error) { return n, nil }
func (n nameShows) Show(context.Context, string) (metadata.Show, error) {
	return metadata.Show{}, metadata.ErrShowNotFound
}

// A saved TVDB show default with no TVDB key: matching an outside
// torrent to a show looks it up on TMDB instead of finding nothing.
func TestMatchShowsWithKeylessTVDBDefault(t *testing.T) {
	ctx := context.Background()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
			VALUES ('what_to_pick', 'show_details_source', 'tvdb', '', '{}', '', '{}')
			ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tmdb := nameShows{{Source: "tmdb", Name: "Strike", Year: 2017, IDs: map[string]string{"tmdb": "72748"}}}
	sources := metadata.ShowSources{"tmdb": tmdb, "tvdb": metadata.TVDBOrTMDB{TVDB: &metadata.TVDB{}, TMDB: tmdb}}
	a := &Web{Store: s, ShowSource: sources.Get}
	cs, err := a.candidatesFor(ctx, guess{kind: "show", title: "Strike"})
	if err != nil || len(cs) != 1 || cs[0].ID != "tmdb:72748" {
		t.Fatalf("candidates %+v, err %v", cs, err)
	}
}
