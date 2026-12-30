package database

import (
	"context"
	"database/sql"
	"testing"
)

// 0239 rebuilds downloaders to allow the built-in adapters and keeps every
// Downloader, its id and its settings.
func TestDownloadersKeptByBuiltinAdaptersMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 238)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO downloaders (id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url, category, priority, tags) VALUES
			(2, 'c', '{"kind":"user"}', 'u', '{}', 'qBit', 'qbittorrent', 'torrent', 'http://q:8080', 'tv', 2, '["a"]'),
			(5, 'c', '{}', 'u', '{}', 'SAB', 'sabnzbd', 'usenet', 'http://s:8080', 'holyarrs', 1, '[]')`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	const dump = `SELECT group_concat(id||'|'||created_by||'|'||name||'|'||adapter||'|'||protocol||'|'||url||'|'||category||'|'||priority||'|'||tags, char(10))
		FROM (SELECT * FROM downloaders ORDER BY id)`
	var was string
	if err := old.Read().QueryRow(dump).Scan(&was); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var now, check string
	if err := s.Read().QueryRow(dump).Scan(&now); err != nil || now != was {
		t.Fatalf("downloaders changed: %v\nwas  %q\nnow  %q", err, was, now)
	}
	if err := s.Read().QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity check: %q %v", check, err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url) VALUES ('c', '{}', 'u', '{}', 'Built-in', 'holyarrs-torrent', 'torrent', '')`)
		return err
	})
	if err != nil {
		t.Fatalf("a built-in adapter is refused after the update: %v", err)
	}
}
