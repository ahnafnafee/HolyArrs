package library

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A TMDB id copied from a show's TVDB or TVmaze id is another show's on TMDB:
// that other show is neither here already nor on the Never-add list. The show
// itself is still found by its own ids, and a real TMDB id by its number.
func TestShowIDsIgnoreCopiedTMDB(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, ids := range []string{`{"tvdb":"5000","tmdb":"5000"}`, `{"tvmaze":"70","tmdb":"70"}`, `{"tvdb":"11","tvmaze":"12","tmdb":"44"}`, `{"tmdb":"45"}`} {
			for _, q := range []string{
				`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state, keep_up_to_date) VALUES ('', '{}', '', '{}', 'show', ?1, ?1, ?1, 'tvdb', 'by_hand', 'active', 1)`,
				`INSERT INTO never_add (created_at, created_by, updated_at, updated_by, kind, name, source_ids) VALUES ('', '{}', '', '{}', 'show', ?1, ?1)`,
			} {
				if _, err := tx.Exec(q, ids); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		ids  map[string]string
		want bool
	}{
		{"copied TVDB id", map[string]string{"tmdb": "5000"}, false},
		{"copied TVmaze id", map[string]string{"tmdb": "70"}, false},
		{"that show by its TVDB id", map[string]string{"tvdb": "5000", "tmdb": "9"}, true},
		{"that show by its TVmaze id", map[string]string{"tvmaze": "70"}, true},
		{"real TMDB id", map[string]string{"tmdb": "44"}, true},
		{"only a TMDB id stored", map[string]string{"tmdb": "45"}, true},
	} {
		id, err := ShowByIDs(ctx, s.Read(), c.ids)
		if err != nil || (id != 0) != c.want {
			t.Errorf("%s: ShowByIDs = %d, %v, want found %v", c.name, id, err, c.want)
		}
		if on, err := ShowOnNeverAdd(ctx, s.Read(), c.ids); err != nil || on != c.want {
			t.Errorf("%s: ShowOnNeverAdd = %v, %v, want %v", c.name, on, err, c.want)
		}
	}
	for table, index := range map[string]string{"titles": "titles_tmdb", "never_add": "never_add_tmdb"} {
		if plan := queryPlan(t, s, "SELECT id FROM "+table+" WHERE kind = 'show' AND "+storedShowID("tmdb"), "44"); !strings.Contains(plan, index) {
			t.Errorf("%s is read without its index: %s", table, plan)
		}
	}
}

func queryPlan(t *testing.T, s *database.Store, q string, args ...any) string {
	t.Helper()
	rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id, parent, n int
		var d string
		if err := rows.Scan(&id, &parent, &n, &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return strings.Join(out, "; ")
}
