package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0196 adds Library access per person (#1346): people and invite links that
// were there before keep every part.
func TestHiddenPartsMigrationKeepsEverything(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 195)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, password_hash, state, perms, max_rating)
			VALUES (7, 't', '{}', 't', '{}', 'ana', 'member', 'x', 'active', '["ask"]', 'PG')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO invites (hash, created_at, created_by, role, expires_at) VALUES ('h', 't', 7, 'member', '2999-01-01')`)
		return err
	})
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{MainMigrations: upTo(t, 196)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var user, invite string
	if err := s.Read().QueryRowContext(ctx, `SELECT (SELECT hidden_parts FROM users WHERE id = 7), (SELECT hidden_parts FROM invites WHERE hash = 'h')`).Scan(&user, &invite); err != nil {
		t.Fatal(err)
	}
	if user != "[]" || invite != "[]" {
		t.Fatalf("hidden_parts after the upgrade: user %q, invite %q", user, invite)
	}
}
