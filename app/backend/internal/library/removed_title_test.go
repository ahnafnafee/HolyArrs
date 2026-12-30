package library

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestRemovedTitleByID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	exec := func(q string, args ...any) {
		t.Helper()
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(q, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO titles (kind, name, sort_name, year, state, source_ids, metadata_source, why_added, created_at, created_by, updated_at, updated_by)
		VALUES
			('movie', 'Active Movie', 'active movie', 2020, 'active', '{"tmdb":"100"}', 'tmdb', 'by_hand', '', '{}', '', '{}'),
			('movie', 'Removed Movie', 'removed movie', 2021, 'removed', '{"tmdb":"200"}', 'tmdb', 'by_hand', '', '{}', '', '{}'),
			('show', 'Removed Show', 'removed show', 2022, 'removed', '{"tvdb":"300","tmdb":"400","imdb":"tt0500","tvmaze":"600"}', 'tvdb', 'by_hand', '', '{}', '', '{}')`)

	db := st.Read()
	cases := []struct {
		name    string
		kind    string
		idKind  string
		idValue string
		want    bool
	}{
		{"active movie", "movie", "tmdb", "100", false},
		{"removed movie", "movie", "tmdb", "200", true},
		{"removed show tvdb", "show", "tvdb", "300", true},
		{"removed show tmdb", "show", "tmdb", "400", true},
		{"removed show imdb", "show", "imdb", "tt0500", true},
		{"removed show tvmaze", "show", "tvmaze", "600", true},
		{"wrong kind", "show", "tmdb", "200", false},
		{"unknown id kind", "movie", "slug", "200", false},
		{"empty id value", "movie", "tmdb", "", false},
		{"missing id", "movie", "tmdb", "999", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RemovedTitleByID(ctx, db, tc.kind, tc.idKind, tc.idValue)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	for _, idKind := range []string{"tmdb", "tvdb"} {
		rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+removedTitleByIDSQL(idKind), "movie", "200")
		if err != nil {
			t.Fatal(err)
		}
		var plans []string
		for rows.Next() {
			var id, parent, notused int
			var detail string
			if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			plans = append(plans, detail)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		joined := strings.Join(plans, "\n")
		wantIndex := "USING INDEX titles_" + idKind
		if !strings.Contains(joined, wantIndex) || strings.Contains(joined, "SCAN titles") {
			t.Fatalf("unexpected query plan for %s:\n%s", idKind, joined)
		}
	}
}
