package discover

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// The title page says a title is on the Never-add list whenever adding or
// asking would refuse it: a show in the Library also matches an entry brought
// over from an old app that holds only its TVDB id (#2258).
func TestNeverAddOnTitlePage(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
				VALUES ('a', '{}', 'a', '{}', 'show', 'Arcane', 'arcane', '{"tmdb":"94605","tvdb":"371028"}', 'tmdb', 'by_hand', 'active')`,
			`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
				VALUES ('a', '{}', 'a', '{}', 'show', 'Dark', 'dark', '{"tmdb":"70523","tvdb":"334824"}', 'tmdb', 'by_hand', 'active')`,
			`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
				VALUES ('a', '{}', 'a', '{}', 'movie', 'Heat', 'heat', '{"tmdb":"949","imdb":"tt0113277"}', 'tmdb', 'by_hand', 'active')`,
			`INSERT INTO never_add (created_at, created_by, updated_at, updated_by, kind, source_ids, name) VALUES
				('a', '{}', 'a', '{}', 'show', '{"tvdb":"371028"}', 'Arcane'),
				('a', '{}', 'a', '{}', 'show', '{"tmdb":"1399"}', 'Not owned'),
				('a', '{}', 'a', '{}', 'movie', '{"imdb":"tt0113277"}', 'Heat')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	db := s.Read()
	for _, c := range []struct {
		name string
		id   int64
		want bool
	}{
		{"owned show, entry by TVDB only", 1, true},
		{"owned show, not listed", 2, false},
	} {
		got, err := ownedShowNeverAdd(ctx, db, c.id)
		if err != nil || got != c.want {
			t.Errorf("%s: never_add = %v (err %v), want %v", c.name, got, err, c.want)
		}
	}
	// Rows of cards keep their one TMDB lookup: the extra ids are read only
	// for the title page, and a TMDB entry still counts on its own.
	h := testHandlers(s, &metadata.Static{})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	for _, c := range []struct {
		name, kind, tmdb string
		want             bool
	}{
		{"show not owned, entry by TMDB", "show", "1399", true},
		{"show not owned, not listed", "show", "1", false},
		{"owned movie, entry by IMDb only (movies block on TMDB only)", "movie", "949", false},
	} {
		_, never, err := h.LibraryJoin(ctx, metadata.DiscoverItem{Kind: c.kind, TMDBID: c.tmdb}, 1)
		if err != nil || never != c.want {
			t.Errorf("%s: never_add = %v (err %v), want %v", c.name, never, err, c.want)
		}
	}
	// Odd stored ids (a number, bad JSON) never break the page.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET source_ids = '{"tmdb":70523,"tvdb":334824}' WHERE id = 2`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := ownedShowNeverAdd(ctx, db, 2); err != nil || got {
		t.Errorf("numeric ids: %v %v", got, err)
	}
}
