package database

import (
	"context"
	"database/sql"
	"testing"
)

func TestPilotMigrationPreservesSeasonChoices(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{MainMigrations: migrationsUpTo(t, 178)})
	if err != nil {
		t.Fatal(err)
	}
	choices := []any{nil, "all", "future", "latest", "none"}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for i, choice := range choices {
			if _, err := tx.Exec(`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, season_choice) VALUES (?, 't', '{}', 't', '{}', 'show', 'Show', 'show', 'tmdb', 'by_hand', ?)`, i+1, choice); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, want := range choices {
		var got any
		if err := s.Read().QueryRow("SELECT season_choice FROM titles WHERE id = ?", i+1).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("title %d choice %v, want %v", i+1, got, want)
		}
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET season_choice = 'pilot' WHERE id = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
