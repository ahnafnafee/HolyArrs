package database

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 0170 closes the failed and vanished downloads a removed Downloader
// left open; a dangerous-files one keeps its reason, and a live Downloader's
// failed download and a finished one are not touched.
func TestRemovedDownloaderDownloadsMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 169)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO downloaders(id,created_at,created_by,updated_at,updated_by,name,adapter,protocol,url,state,removed) VALUES(1,'a','{}','b','{}','SABnzbd (removed 1)','sabnzbd','usenet','http://sab','disabled',1)`,
			`INSERT INTO downloaders(id,created_at,created_by,updated_at,updated_by,name,adapter,protocol,url,state,removed) VALUES(2,'a','{}','b','{}','qBit','qbittorrent','torrent','http://q','ok',0)`,
			`INSERT INTO downloads(id,created_at,created_by,updated_at,updated_by,downloader_id,external_id,state,state_reason,started_by) VALUES
				(14,'a','{}','2026-11-20T00:00:00Z','{}',1,'f','failed','the Downloader says Repair failed','{}'),
				(15,'a','{}','b','{}',1,'v','vanished',NULL,'{}'),
				(16,'a','{}','b','{}',1,'x','failed','dangerous files: a.exe','{}'),
				(17,'a','{}','b','{}',1,'d','finished',NULL,'{}'),
				(18,'a','{}','b','{}',2,'o','failed','other','{}')`,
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

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := map[int]string{14: "cleaned|the Downloader was removed|2026-11-20T00:00:00Z", 15: "cleaned|the Downloader was removed|b",
		16: "cleaned|dangerous files: a.exe|b", 17: "finished||", 18: "failed|other|"}
	for id, w := range want {
		var got string
		if err := s.Read().QueryRow(`SELECT state || '|' || COALESCE(state_reason, '') || '|' || COALESCE(cleaned_at, '') FROM downloads WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("download %d: %q, want %q", id, got, w)
		}
	}
}
