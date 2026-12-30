package database

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
)

const slotIDsMeta = "'2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}'"

func slotIDsLibrary(items int) []string {
	return []string{
		`INSERT INTO library_folders (id, path, kind, label, health, same_disk_as, created_at, created_by, updated_at, updated_by) VALUES (2, '/nowhere', 'show', 'S', 'ok', '[]', ` + slotIDsMeta + `)`,
		`INSERT INTO titles (id, kind, name, sort_name, gate_driver, metadata_source, new_parts_policy, release_gate, why_added, status, state, created_at, created_by, updated_at, updated_by) VALUES (1, 'show', 'x', 'x', 'none', 'local', 'all', 'released', 'by_hand', 'released', 'active', ` + slotIDsMeta + `)`,
		`INSERT INTO versions (id, title_id, label, pick_rules_id, library_folder_id, folder_name, created_at, created_by, updated_at, updated_by) SELECT 1, 1, 'HD', id, 2, 'x', ` + slotIDsMeta + ` FROM pick_rules LIMIT 1`,
		fmt.Sprintf(`INSERT INTO items (id, title_id, kind, created_at, created_by, updated_at, updated_by) WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < %d) SELECT i, 1, 'episode', `, items) + slotIDsMeta + ` FROM n`,
	}
}

// A removed Slot's id is never given to another Slot, on a new install, after
// an update, and for ids removed before the update.
func TestSlotIDsNeverReused(t *testing.T) {
	ctx := context.Background()
	for _, upgrade := range []bool{false, true} {
		t.Run(fmt.Sprint("upgrade ", upgrade), func(t *testing.T) {
			dir := t.TempDir()
			fill := func(s *Store) {
				t.Helper()
				qs := append(slotIDsLibrary(4),
					`INSERT INTO slots (id, item_id, version_id, state, last_reason, keep_up_to_date, created_at, created_by, updated_at, updated_by) VALUES (3, 1, 1, 'in_library', 'why', 1, `+slotIDsMeta+`), (5, 2, 1, 'wanted', NULL, NULL, `+slotIDsMeta+`)`,
					// Left by Slots removed long ago.
					`INSERT INTO imports (from_path, kind, plan, mode, state, created_at, created_by, updated_at, updated_by) VALUES ('/d', 'show', '[{"target_slot_ids":[41]}]', 'auto', 'done', `+slotIDsMeta+`)`,
					`INSERT INTO new_episode_notices (title_id, slot_id, arrived_at) VALUES (1, 40, '')`)
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					for _, q := range qs {
						if _, err := tx.Exec(q); err != nil {
							return fmt.Errorf("%s: %w", q, err)
						}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			if upgrade {
				old, err := Open(dir, Options{MainMigrations: upTo(t, 285)})
				if err != nil {
					t.Fatal(err)
				}
				fill(old)
				if err := old.Close(); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Open(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			if !upgrade {
				fill(s)
			}
			var kept string
			if err := s.Read().QueryRow(`SELECT group_concat(id || state || coalesce(last_reason, '-') || coalesce(keep_up_to_date, '-') || item_id, ' ') FROM slots`).Scan(&kept); err != nil || kept != "3in_librarywhy11 5wanted--2" {
				t.Fatalf("Slots after the step: %q %v", kept, err)
			}
			var broken int
			if err := s.Read().QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&broken); err != nil || broken != 0 {
				t.Fatalf("broken links: %d %v", broken, err)
			}
			add := func(item int) (id int64) {
				t.Helper()
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					r, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by) VALUES (?, 1, 'wanted', `+slotIDsMeta+`)`, item)
					if err != nil {
						return err
					}
					id, err = r.LastInsertId()
					return err
				}); err != nil {
					t.Fatal(err)
				}
				return id
			}
			first := add(3)
			if upgrade && first <= 41 {
				t.Errorf("new Slot got id %d, one an old record may name", first)
			}
			if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM items WHERE id = 3"); return err }); err != nil {
				t.Fatal(err)
			}
			if again := add(4); again <= first {
				t.Errorf("removed id %d came back as %d", first, again)
			}
		})
	}
}

// The step keeps every column, key and index of the table.
func TestSlotIDsStepKeepsTheTable(t *testing.T) {
	dir := t.TempDir()
	shape := func(opt Options) (out []string) {
		t.Helper()
		s, err := Open(dir, opt)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		for _, q := range []string{
			`SELECT cid || name || type || "notnull" || coalesce(dflt_value, '-') || pk FROM pragma_table_info('slots') ORDER BY cid`,
			`SELECT "from" || "table" || "to" || on_update || on_delete FROM pragma_foreign_key_list('slots') ORDER BY 1`,
			`SELECT name || coalesce(sql, 'unique') FROM sqlite_schema WHERE type IN ('index', 'trigger') AND tbl_name = 'slots' ORDER BY name`,
			`SELECT substr(sql, instr(sql, 'CHECK'), instr(sql, 'file_id') - instr(sql, 'CHECK')) FROM sqlite_schema WHERE name = 'slots'`,
		} {
			rows, err := s.Read().Query(q)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var v string
				if err := rows.Scan(&v); err != nil {
					t.Fatal(err)
				}
				out = append(out, v)
			}
			if err := rows.Close(); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	before, after := shape(Options{MainMigrations: upTo(t, 285)}), shape(Options{})
	if len(before) < 25 || !slices.Equal(before, after) {
		t.Errorf("slots changed:\nbefore %q\nafter  %q", before, after)
	}
}
