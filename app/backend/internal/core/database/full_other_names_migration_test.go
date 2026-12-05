package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// 0171 marks movies and shows whose other names filled the old cap of 30 as
// never fetched, so the next refresh rebuilds the list. Shorter lists
// and artists keep their date.
func TestFullOtherNamesMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 166)})
	if err != nil {
		t.Fatal(err)
	}
	names := func(n int) string {
		var s []string
		for i := range n {
			s = append(s, fmt.Sprintf(`"Name %d"`, i))
		}
		return "[" + strings.Join(s, ",") + "]"
	}
	rows := []struct {
		id      int
		kind    string
		aliases string
	}{{1, "movie", names(30)}, {2, "show", names(31)}, {3, "movie", names(29)}, {4, "artist", names(30)}}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, r := range rows {
			if _, err := tx.Exec(`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, aliases, refreshed_at)
				VALUES (?, 'c', '{"kind":"system"}', 'u', '{"kind":"system"}', ?, 'T', 't', 'tmdb', 'by_hand', ?, '2026-11-01T00:00:00Z')`, r.id, r.kind, r.aliases); err != nil {
				return err
			}
		}
		return nil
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
	for id, wantNull := range map[int]bool{1: true, 2: true, 3: false, 4: false} {
		var at sql.NullString
		if err := s.Read().QueryRow(`SELECT refreshed_at FROM titles WHERE id = ?`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		if at.Valid == wantNull {
			t.Errorf("title %d: refreshed_at %v, want cleared %v", id, at, wantNull)
		}
	}
}
