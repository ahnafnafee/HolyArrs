package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0103 rebuilds own_traits to allow the size kind and keeps every trait, its
// id, and the AUTOINCREMENT mark, so a removed trait's id is never reused.
func TestOwnTraitsKeptBySizeMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 102)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO own_traits (id, created_at, updated_at, name, match, terms, source, source_id, specs) VALUES
			(3, 'c', 'u', 'Remux', 'name', '["remux"]', '', '', '[]'),
			(9, 'c', 'u', 'TRaSH HDR', 'group', '["x"]', 'trash', 'abc', '[{"k":1}]')`)
		if err != nil {
			return err
		}
		// A removed trait leaves the counter above the highest id left.
		_, err = tx.Exec(`INSERT INTO own_traits (id, created_at, updated_at, name, match) VALUES (12, 'c', 'u', 'Gone', 'name')`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM own_traits WHERE id = 12`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.Read().QueryRow(`SELECT count(*) FROM own_traits WHERE
		(id = 3 AND name = 'Remux' AND match = 'name' AND terms = '["remux"]') OR
		(id = 9 AND source = 'trash' AND source_id = 'abc' AND specs = '[{"k":1}]')`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("traits kept %d %v", n, err)
	}
	var id int64
	err = s.Write(ctx, func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO own_traits (created_at, updated_at, name, match, terms) VALUES ('c', 'u', 'Huge', 'size', '["60-"]')`)
		if err != nil {
			return err
		}
		id, err = r.LastInsertId()
		return err
	})
	if err != nil {
		t.Fatalf("size trait: %v", err)
	}
	if id <= 12 {
		t.Fatalf("a removed trait's id came back: %d", id)
	}
	// The name stays unique without regard to case.
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO own_traits (created_at, updated_at, name, match) VALUES ('c', 'u', 'remux', 'name')`)
		return err
	})
	if err == nil {
		t.Fatal("a second trait named remux was accepted")
	}
}

// 0234 widens the match check of own_traits so a trait can match by specs.
// It keeps every trait with all its columns, the counter that never gives an
// id again, both unique indexes, and the formats that point at a trait.
func TestOwnTraitsKeptBySpecsMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 230)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO own_traits (id, created_at, created_by, updated_at, updated_by, name, match, terms, source, source_id, specs, renamed) VALUES
			(3, 'c', '{"kind":"user"}', 'u', '{}', 'Remux', 'name', '["remux"]', '', '', '[]', 0),
			(9, 'c', '{}', 'u', '{"kind":"system"}', 'Old app HDR', 'name', '[]', 'import', 'sonarr:5', '[{"k":1}]', 1),
			(10, 'c', '{}', 'u', '{}', 'Huge', 'size', '["60-"]', '', '', '[]', 0),
			(12, 'c', '{}', 'u', '{}', 'Gone', 'group', '["x"]', '', '', '[]', 0)`); err != nil {
			return err
		}
		// A removed trait leaves the counter above the highest id left.
		if _, err := tx.Exec(`DELETE FROM own_traits WHERE id = 12`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO compat_formats (side, name, body, trait_id, skipped, created_at, created_by, updated_at, updated_by) VALUES
			('sonarr', 'HDR', '{}', 9, '', 'c', 'x', 'u', 'x'),
			('radarr', 'Remux', '{}', 3, '', 'c', 'x', 'u', 'x'),
			('radarr', 'Skipped', '{}', NULL, 'cannot test', 'c', 'x', 'u', 'x')`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	const dumpTraits = `SELECT group_concat(id||'|'||created_at||'|'||created_by||'|'||updated_at||'|'||updated_by||'|'||name||'|'||match||'|'||terms||'|'||source||'|'||source_id||'|'||specs||'|'||renamed, char(10))
		FROM (SELECT * FROM own_traits ORDER BY id)`
	const dumpFormats = `SELECT group_concat(id||'|'||side||'|'||name||'|'||ifnull(trait_id, 'none')||'|'||skipped, char(10))
		FROM (SELECT * FROM compat_formats ORDER BY id)`
	var traits, formats string
	if err := old.Read().QueryRow(dumpTraits).Scan(&traits); err != nil {
		t.Fatal(err)
	}
	if err := old.Read().QueryRow(dumpFormats).Scan(&formats); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var gotTraits, gotFormats, check string
	if err := s.Read().QueryRow(dumpTraits).Scan(&gotTraits); err != nil || gotTraits != traits {
		t.Fatalf("traits changed: %v\nwas  %q\nnow  %q", err, traits, gotTraits)
	}
	if err := s.Read().QueryRow(dumpFormats).Scan(&gotFormats); err != nil || gotFormats != formats {
		t.Fatalf("formats changed: %v\nwas  %q\nnow  %q", err, formats, gotFormats)
	}
	if err := s.Read().QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity check: %q %v", check, err)
	}
	rows, err := s.Read().Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Fatal("a row breaks a foreign key after the update")
	}
	_ = rows.Close()

	insert := func(q string) error {
		return s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q); return err })
	}
	if err := insert(`INSERT INTO own_traits (created_at, updated_at, name, match, specs) VALUES ('c', 'u', 'Latino', 'specs', '[{"kind":"language","value":"es-419"}]')`); err != nil {
		t.Fatalf("a specs trait: %v", err)
	}
	var id int64
	if err := s.Read().QueryRow(`SELECT id FROM own_traits WHERE name = 'Latino'`).Scan(&id); err != nil || id <= 12 {
		t.Fatalf("a removed trait's id came back: %d %v", id, err)
	}
	for name, q := range map[string]string{
		"an unknown match":       `INSERT INTO own_traits (created_at, updated_at, name, match) VALUES ('c', 'u', 'Other', 'everything')`,
		"a name in another case": `INSERT INTO own_traits (created_at, updated_at, name, match) VALUES ('c', 'u', 'remux', 'name')`,
		"a source seen twice":    `INSERT INTO own_traits (created_at, updated_at, name, match, source, source_id) VALUES ('c', 'u', 'Again', 'name', 'import', 'sonarr:5')`,
		"specs that are no JSON": `INSERT INTO own_traits (created_at, updated_at, name, match, specs) VALUES ('c', 'u', 'Broken', 'specs', 'not json')`,
	} {
		if err := insert(q); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A format still lets go of a trait that is removed.
	if err := insert(`DELETE FROM own_traits WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.Read().QueryRow(`SELECT count(*) FROM compat_formats WHERE name = 'Remux' AND trait_id IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the format of a removed trait kept its trait: %d %v", n, err)
	}
	_ = s.Close()

	// The next start has nothing left to update.
	again, err := Open(dir, Options{})
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	_ = again.Close()
}
