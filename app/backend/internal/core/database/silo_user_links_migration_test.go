package database

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
)

// 0184 rebuilds user_links to add the silo provider; every link, its token
// and the index on user_id stay as they were.
func TestUserLinksKeptBySiloMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 183)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (1, 't', '{}', 't', '{}', 'luis', 'owner', 'HASH')`,
			`INSERT INTO user_links(user_id, provider, external_id, external_name, created_at, token_secret_id) VALUES (1, 'plex', 'p1', 'Luis', 'a', 9)`,
			`INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (1, 'jellyfin', 'j1', 'luis', 'b')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cols := downloaderRows(t, old.Read(), "SELECT name, type, \"notnull\", dflt_value, pk FROM pragma_table_info('user_links') ORDER BY cid")
	before := downloaderRows(t, old.Read(), "SELECT * FROM user_links ORDER BY provider")
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 184)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := downloaderRows(t, s.Read(), "SELECT name, type, \"notnull\", dflt_value, pk FROM pragma_table_info('user_links') ORDER BY cid"); !reflect.DeepEqual(got, cols) {
		t.Fatalf("columns changed: %v", got)
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM user_links ORDER BY provider"); !reflect.DeepEqual(got, before) {
		t.Fatal("links changed during rebuild")
	}
	if got := downloaderRows(t, s.Read(), "SELECT name FROM sqlite_master WHERE type='index' AND name='user_links_user'"); len(got) != 1 {
		t.Fatal("user_links_user index lost")
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (1, 'silo', 's1', 'luis', 'c')`)
		return err
	})
	if err != nil {
		t.Fatalf("silo provider refused: %v", err)
	}
	// Deleting the person still deletes their links.
	err = s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(`DELETE FROM users WHERE id = 1`); return err })
	if err != nil {
		t.Fatal(err)
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM user_links"); len(got) != 0 {
		t.Fatalf("links outlived their person: %v", got)
	}
}
