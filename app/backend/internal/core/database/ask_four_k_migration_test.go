package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0167 gives ask_four_k to everyone who could ask before, so nobody loses
// 4K on upgrade. People who could not ask, and open invite links,
// are left as they were.
func TestAskFourKGivenToEveryoneWhoCouldAsk(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 166)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (1, 't', '{}', 't', '{}', 'luis', 'owner', 'H', '[]')`,
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (2, 't', '{}', 't', '{}', 'ana', 'member', 'H', '["ask","auto_approve"]')`,
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (3, 't', '{}', 't', '{}', 'bo', 'member', 'H', '[]')`,
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (4, 't', '{}', 't', '{}', 'cy', 'admin', 'H', '["ask","ask_four_k","approve"]')`,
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
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 167)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id, want := range map[int]string{
		1: `[]`,
		2: `["ask","auto_approve","ask_four_k"]`,
		3: `[]`,
		4: `["ask","ask_four_k","approve"]`,
	} {
		var got string
		if err := s.Read().QueryRow("SELECT perms FROM users WHERE id = ?", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("user %d perms %s, want %s", id, got, want)
		}
	}
}
