package database

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// 0190 moves Slots left Missing with a present file (#1744) to looking for a
// better copy; Slots with no file, a file gone from disk, or in another state
// stay as they are.
func TestPresentFilesNotMissingMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 189)})
	if err != nil {
		t.Fatal(err)
	}
	const meta = `'t', '{"kind":"system"}', 't', '{"kind":"system"}'`
	qs := []string{
		`INSERT INTO library_folders (id, created_at, created_by, updated_at, updated_by, path, kind, label, health) VALUES (1, ` + meta + `, 'C:/music', 'music', 'Music', 'ok')`,
		`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, status, state, gate_driver, keep_up_to_date)
			VALUES (1, ` + meta + `, 'artist', 'Lab Band', 'lab band', '{}', 'musicbrainz', 'by_hand', 'running', 'active', 'none', 1)`,
		`INSERT INTO versions (id, created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date)
			VALUES (1, ` + meta + `, 1, 'Main', (SELECT min(id) FROM pick_rules), 1, 'Lab Band', 1, 1)`,
	}
	// slot id, state, file state ("" = no file)
	cases := []struct{ state, file, want string }{
		{"wanted", "present", "better_wanted"},
		{"wanted", "missing", "wanted"},
		{"wanted", "", "wanted"},
		{"in_library", "present", "in_library"},
		{"better_wanted", "present", "better_wanted"},
		{"not_out_yet", "", "not_out_yet"},
	}
	for i, c := range cases {
		id := i + 1
		qs = append(qs,
			fmt.Sprintf(`INSERT INTO items (id, created_at, created_by, updated_at, updated_by, title_id, kind) VALUES (%d, 't', '{}', 't', '{}', 1, 'track')`, id),
			fmt.Sprintf(`INSERT INTO slots (id, created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (%d, 't', '{}', 't', '{}', %d, 1, '%s')`, id, id, c.state))
		if c.file != "" {
			qs = append(qs,
				fmt.Sprintf(`INSERT INTO files (id, created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state) VALUES (%d, 't', '{}', 't', '{}', 1, 'Lab Band/%d.xyz', 't', 'adopted', 'none', '%s')`, id, id, c.file),
				fmt.Sprintf(`UPDATE slots SET file_id = %d WHERE id = %d`, id, id))
		}
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range qs {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("%w: %s", err, q)
			}
		}
		return nil
	})
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{MainMigrations: upTo(t, 190)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, c := range cases {
		var st string
		if err := s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", i+1).Scan(&st); err != nil {
			t.Fatal(err)
		}
		if st != c.want {
			t.Errorf("%s with file %q: %s, want %s", c.state, c.file, st, c.want)
		}
	}
}
