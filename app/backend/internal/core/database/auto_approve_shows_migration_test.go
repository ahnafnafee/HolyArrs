package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0210 splits auto-approve by kind: everyone and everything that had the one
// switch gets the show one too, so nothing changes on upgrade.
func TestAutoApproveShowsGivenWhereAutoApproveWas(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 209)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (1, 't', '{}', 't', '{}', 'ana', 'member', 'H', '["ask","auto_approve"]')`,
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash, perms) VALUES (2, 't', '{}', 't', '{}', 'bo', 'member', 'H', '["ask"]')`,
			`INSERT INTO invites(hash, created_at, created_by, role, perms, expires_at) VALUES ('h', 't', 1, 'member', '["ask","auto_approve"]', 't')`,
			`INSERT INTO settings(grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('this_app', 'sign_in_new_people_perms', '["ask","auto_approve"]', 't', '{}', 't', '{}')`,
			`INSERT INTO settings(grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('this_app', 'ask_owner_auto_approve', 'false', 't', '{}', 't', '{}')`,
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

	s, err := Open(dir, Options{MainMigrations: upTo(t, 210)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	both := `["ask","auto_approve","auto_approve_shows"]`
	for query, want := range map[string]string{
		"SELECT perms FROM users WHERE id = 1":                                     both,
		"SELECT perms FROM users WHERE id = 2":                                     `["ask"]`,
		"SELECT perms FROM invites":                                                both,
		"SELECT value FROM settings WHERE key = 'sign_in_new_people_perms'":        both,
		"SELECT value FROM settings WHERE key = 'ask_owner_auto_approve_shows'": "false",
	} {
		var got string
		if err := s.Read().QueryRow(query).Scan(&got); err != nil {
			t.Fatal(query, err)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", query, got, want)
		}
	}
}
