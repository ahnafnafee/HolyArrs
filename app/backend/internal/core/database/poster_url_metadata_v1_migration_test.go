package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0233 moves poster addresses saved under the official server's old /v1/img/
// root to /metadata/v1/img/ and leaves every other address alone.
func TestPosterURLMovesToMetadataV1(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 232)})
	if err != nil {
		t.Fatal(err)
	}
	urls := map[int]string{
		1: "https://api.holyarrs.com/v1/img/album/abc/500.webp?v=2",
		2: "https://api.holyarrs.com/metadata/v1/img/album/abc/500.webp",
		3: "https://image.tmdb.org/t/p/w342/x.jpg",
		4: "https://self.example/v1/img/album/abc/500.webp",
		5: "",
		6: "https://API.holyarrs.com/v1/img/x",
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for id, u := range urls {
			if _, err := tx.Exec(`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, poster_url)
				VALUES (?, 'c', '{"kind":"system"}', 'u', '{"kind":"system"}', 'movie', 'T', 't', 'tmdb', 'by_hand', ?)`, id, u); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 233)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := map[int]string{1: "https://api.holyarrs.com/metadata/v1/img/album/abc/500.webp?v=2"}
	for id, u := range urls {
		w, ok := want[id]
		if !ok {
			w = u
		}
		var got string
		if err := s.Read().QueryRow("SELECT poster_url FROM titles WHERE id = ?", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("title %d: %q, want %q", id, got, w)
		}
	}
}
