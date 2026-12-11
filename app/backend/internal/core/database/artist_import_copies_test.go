package database

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// 0186 marks the extra copies an import run again left of an artist
// (#1552) deleted: the copy with files stays, and a copy that holds files,
// is followed, was added by hand or sits in another folder is left alone.
func TestArtistImportCopiesMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 185)})
	if err != nil {
		t.Fatal(err)
	}
	const meta = `'2026-10-01T00:00:00.000000000Z', '{"kind":"system"}', '2026-10-01T00:00:00.000000000Z', '{"kind":"system"}'`
	artist := func(id int, mbid, why, folder string) []string {
		return []string{
			fmt.Sprintf(`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, status, state, gate_driver, keep_up_to_date)
				VALUES (%d, %s, 'artist', 'Lab Band', 'lab band', '{"musicbrainz":"%s"}', 'musicbrainz', '%s', 'running', 'active', 'none', 1)`, id, meta, mbid, why),
			fmt.Sprintf(`INSERT INTO versions (id, created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date)
				VALUES (%d, %s, %d, 'Main', (SELECT min(id) FROM pick_rules), 1, '%s', 1, 1)`, id, meta, id, folder),
			fmt.Sprintf(`INSERT INTO items (id, created_at, created_by, updated_at, updated_by, title_id, kind) VALUES (%d, 't', '{}', 't', '{}', %d, 'track')`, id, id),
			fmt.Sprintf(`INSERT INTO slots (id, created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (%d, 't', '{}', 't', '{}', %d, %d, 'wanted')`, id, id, id),
		}
	}
	qs := []string{
		`INSERT INTO library_folders (id, created_at, created_by, updated_at, updated_by, path, kind, label, health) VALUES (1, ` + meta + `, 'C:/music', 'music', 'Music', 'ok')`,
		`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (1, 't', '{}', 't', '{}', 'luis', 'owner', 'HASH')`,
	}
	qs = append(qs, artist(1, "a-1", "import", "Lab Band")...)     // first copy, no files: deleted
	qs = append(qs, artist(2, "a-1", "import", "lab band")...)     // holds a file: kept
	qs = append(qs, artist(3, "a-1", "import", "Lab Band")...)     // deleted
	qs = append(qs, artist(4, "a-1", "import", "Lab Band")...)     // followed: left alone
	qs = append(qs, artist(5, "a-1", "by_hand", "Lab Band")...)    // added by hand: left alone
	qs = append(qs, artist(6, "a-1", "import", "Lab Band (2)")...) // other folder: left alone
	qs = append(qs, artist(7, "b-2", "import", "Other")...)        // one copy only
	qs = append(qs,
		`INSERT INTO files (id, created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state) VALUES (1, 't', '{}', 't', '{}', 2, 'Lab Band/a.flac', 't', 'adopted', 'none', 'present')`,
		`UPDATE slots SET state = 'in_library', file_id = 1 WHERE id = 2`,
		`INSERT INTO follows (user_id, title_id, created_at) VALUES (1, 4, 't')`,
	)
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
	s, err := Open(dir, Options{MainMigrations: upTo(t, 186)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db := s.Read()
	for id, want := range map[int]string{1: "removed", 2: "active", 3: "removed", 4: "active", 5: "active", 6: "active", 7: "active"} {
		var state, slot string
		var keep, vkeep int
		if err := db.QueryRow(`SELECT t.state, t.keep_up_to_date, v.keep_up_to_date, s.state FROM titles t JOIN versions v ON v.title_id = t.id
			JOIN slots s ON s.version_id = v.id WHERE t.id = ?`, id).Scan(&state, &keep, &vkeep, &slot); err != nil {
			t.Fatal(err)
		}
		if state != want {
			t.Errorf("artist %d: %s, want %s", id, state, want)
		}
		if want == "removed" && (keep != 0 || vkeep != 0 || slot != "removed") {
			t.Errorf("artist %d: keep %d/%d, slot %s", id, keep, vkeep, slot)
		}
	}
	var n, keep int
	if err := db.QueryRow("SELECT count(*), max(keep) FROM artist_copy_merges").Scan(&n, &keep); err != nil || n != 2 || keep != 2 {
		t.Fatalf("merge record: %d copies kept as %d, %v", n, keep, err)
	}
}
