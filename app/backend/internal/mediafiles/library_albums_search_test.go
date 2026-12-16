package mediafiles

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestLibraryAlbumsBatchArtistLookup(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()

	var a1, a2 int64
	err = st.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date)
			VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'artist', 'Artist One', 'artist one', 2020, 'musicbrainz', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`)
		if err != nil {
			return err
		}
		a1, _ = res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date)
			VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'artist', 'Hidden Artist', 'hidden artist', 2020, 'musicbrainz', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`)
		if err != nil {
			return err
		}
		a2, _ = res.LastInsertId()
		for _, p := range []struct {
			tid  int64
			name string
		}{{a1, "Moonlight Sonata"}, {a2, "Moonlight Shadow"}} {
			if _, err := tx.Exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, name, source_ids, included, keep_up_to_date)
				VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', ?, 'album', ?, '{}', 1, 1)`, p.tid, p.name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	h := &Handlers{Store: st}
	req := httptest.NewRequest("GET", "/api/v1/library/search?q=moonlight", nil)
	got, err := h.libraryAlbums(req, []string{"moonlight"}, func(ti Title) bool { return ti.ID == a1 })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Moonlight Sonata" || got[0].Artist != "Artist One" {
		t.Fatalf("unexpected albums: %+v", got)
	}
}

func TestLibraryAlbumsChunkedCapStopsEarlyAndSkipsHiddenFirstChunk(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()

	// Create 30 artists and 30 matching albums ("Echo 01".."Echo 30").
	var ids []int64
	err = st.Write(ctx, func(tx *sql.Tx) error {
		for i := 1; i <= 30; i++ {
			res, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date)
				VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'artist', 'Artist', 'artist', 2020, 'musicbrainz', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`)
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			ids = append(ids, id)
			name := "Echo " + string([]byte{'0' + byte(i/10), '0' + byte(i%10)})
			if _, err := tx.Exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, name, source_ids, included, keep_up_to_date)
				VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', ?, 'album', ?, '{}', 1, 1)`, id, name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	h := &Handlers{Store: st}
	req := httptest.NewRequest("GET", "/api/v1/library/search?q=echo", nil)

	// When all 30 are visible, it caps at librarySearchMax and stops after the first chunk.
	visibleCalls := 0
	got, err := h.libraryAlbums(req, []string{"echo"}, func(Title) bool {
		visibleCalls++
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != librarySearchMax {
		t.Fatalf("got %d albums, want %d", len(got), librarySearchMax)
	}
	if visibleCalls > librarySearchMax {
		t.Fatalf("resolved %d artists, want <= %d", visibleCalls, librarySearchMax)
	}

	// When the first librarySearchMax artists are hidden, it still resolves the second chunk.
	cutoff := ids[librarySearchMax-1]
	got2, err := h.libraryAlbums(req, []string{"echo"}, func(ti Title) bool {
		return ti.ID > cutoff
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got2) != 30-librarySearchMax {
		t.Fatalf("got %d albums from second chunk, want %d", len(got2), 30-librarySearchMax)
	}
}
