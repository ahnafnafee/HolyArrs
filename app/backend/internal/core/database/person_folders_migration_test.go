package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0173 gives each person's ask settings a movie and a show folder. Every row
// that was there keeps its values and starts with no folder (the Request
// settings' folder, as before).
func TestPersonFoldersMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 171)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (1, 't', '{}', 't', '{}', 'maria', 'member', 'HASH')`,
			`INSERT INTO user_ask_settings (user_id, movies_per_week, email) VALUES (1, 3, 'maria@example.test')`,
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
	s, err := Open(dir, Options{MainMigrations: upTo(t, 173)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var movies sql.NullInt64
	var email string
	if err := s.Read().QueryRow("SELECT movies_per_week, email FROM user_ask_settings WHERE user_id = 1 AND movie_folder_id IS NULL AND show_folder_id IS NULL AND music_folder_id IS NULL").Scan(&movies, &email); err != nil || movies.Int64 != 3 || email != "maria@example.test" {
		t.Fatalf("row changed: %v %v %v", movies, email, err)
	}
}
