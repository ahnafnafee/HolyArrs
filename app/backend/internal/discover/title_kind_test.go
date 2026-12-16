package discover

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A list too long to name by ID is still read for its kind only.
func TestTitleFactsReadOneKind(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	ids := map[string]int64{}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		const meta = `created_at, created_by, updated_at, updated_by`
		const by = `'2026-01-01T00:00:00Z', '{"kind":"system"}', '2026-01-01T00:00:00Z', '{"kind":"system"}'`
		r, err := tx.Exec(`INSERT INTO library_folders (` + meta + `, label, kind, path, health) VALUES (` + by + `, 'x', 'movie', '/x', 'ok')`)
		if err != nil {
			return err
		}
		folder, _ := r.LastInsertId()
		for _, kind := range []string{"movie", "show"} {
			r, err := tx.Exec(`INSERT INTO titles (`+meta+`, kind, gate_driver, name, sort_name, aliases, source_ids, metadata_source, new_parts_policy, release_gate, music_types, why_added, artwork, status, state, keep_up_to_date)
				VALUES (`+by+`, ?, 'none', 'n', 'n', '[]', '{}', 'tmdb', 'all', 'released', '[]', 'by_hand', '[]', 'released', 'active', 1)`, kind)
			if err != nil {
				return err
			}
			ids[kind], _ = r.LastInsertId()
			if _, err := tx.Exec(`INSERT INTO versions (`+meta+`, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date)
				VALUES (`+by+`, ?, 'Main', (SELECT min(id) FROM pick_rules), ?, 'f', 1, 1)`, ids[kind], folder); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(kind string) *titleFacts {
		c, err := WithTitleFacts(ctx, s.Read(), mediafiles.SelectTitleKind(kind))
		if err != nil {
			t.Fatal(err)
		}
		return factsOf(c)
	}
	if f := read("show"); len(f.versions) != 1 || len(f.versions[ids["show"]]) != 1 {
		t.Errorf("show facts: %v", f.versions)
	}
	if f := read(""); len(f.versions) != 2 {
		t.Errorf("all facts: %v", f.versions)
	}
}
