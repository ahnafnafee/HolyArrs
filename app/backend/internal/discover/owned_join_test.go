package discover

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// A card for a title a media server holds in a library counted as owned
// names that server, though the title is not in the Library; a switched-off
// server names nothing.
func TestLibraryJoinOwnedOn(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO media_servers(id, created_at, created_by, updated_at, updated_by, name, kind, url) VALUES (1, 'a', '{}', 'a', '{}', 'Debrid Plex', 'plex', 'http://p')`,
			`INSERT INTO media_servers(id, created_at, created_by, updated_at, updated_by, name, kind, url, enabled) VALUES (2, 'a', '{}', 'a', '{}', 'Old Jellyfin', 'jellyfin', 'http://j', 0)`,
			`INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (1, 'movie', 'tmdb:603', '11', 'a'), (2, 'movie', 'tmdb:603', 'x', 'a'), (2, 'show', 'tmdb:1396', 'y', 'a')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := testHandlers(s, &metadata.Static{})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	v, _, err := h.LibraryJoin(ctx, metadata.DiscoverItem{Kind: "movie", TMDBID: "603"}, 1)
	if err != nil || v.InLibrary || !slices.Equal(v.OwnedOn, []string{"Debrid Plex"}) {
		t.Fatalf("owned movie: %+v %v", v.OwnedOn, err)
	}
	v, _, err = h.LibraryJoin(ctx, metadata.DiscoverItem{Kind: "show", TMDBID: "1396"}, 1)
	if err != nil || len(v.OwnedOn) != 0 {
		t.Fatalf("off server's show: %+v %v", v.OwnedOn, err)
	}
}
