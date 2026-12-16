package database

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
)

// 0207 rebuilds subtitle_sites: every site from an older build keeps every
// field and id, the subtitles that point at a site keep it (the rebuild must
// not set them to NULL through ON DELETE SET NULL), the link still works
// afterwards, and the new refused reason and pause_said can be stored.
func TestSubtitleSiteRefusedMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 206)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO subtitle_sites (id, created_at, created_by, updated_at, updated_by, name, kind, url, secret_ref, state, pause_reason, paused_until, failures, limits, downloads_today, downloads_reset_at, allow_local_network, priority, machine_made)
				VALUES (3, 'c', '{"kind":"system"}', 'u', '{"kind":"system"}', 'Old site', 'opensubtitles', 'https://api.example.test/v1', 9, 'paused', 'login_refused', 'p-until', 2, '{"per_day":20}', 5, 'reset-at', 1, 7, 1)`,
			`INSERT INTO subtitle_sites (id, created_at, created_by, updated_at, updated_by, name, kind, url, state)
				VALUES (8, 'c2', '{}', 'u2', '{}', 'Second site', 'fake', 'http://owned-site', 'enabled')`,
			`INSERT INTO library_folders(id,created_at,created_by,updated_at,updated_by,path,kind,label,health) VALUES(1,'a','{}','b','{}','/owned-library','movie','Movies','ok')`,
			`INSERT INTO titles(id,created_at,created_by,updated_at,updated_by,kind,name,sort_name,year,source_ids,metadata_source,why_added,state) VALUES(1,'a','{}','b','{}','movie','Owned','Owned',2010,'{}','tmdb','by_hand','active')`,
			`INSERT INTO versions(id,created_at,created_by,updated_at,updated_by,title_id,label,pick_rules_id,library_folder_id,folder_name,is_main) VALUES(1,'a','{}','b','{}',1,'HD',(SELECT min(id) FROM pick_rules),1,'Owned (2010)',1)`,
			`INSERT INTO files(id,created_at,created_by,updated_at,updated_by,slot_ids,version_id,relative_path,added_at,release_name,origin,placed_by) VALUES(4,'a','{}','b','{}','[]',1,'Owned (2010)/Owned.mkv','a','Owned.2010','imported','copy')`,
			`INSERT INTO subtitles(id,created_at,created_by,updated_at,updated_by,file_id,language,place,relative_path,site_id,site_name,site_key,origin,state) VALUES(21,'a','{}','b','{}',4,'fr','beside','Owned (2010)/Owned.fr.srt',3,'Old site','k1','fetched','present')`,
			`INSERT INTO subtitles(id,created_at,created_by,updated_at,updated_by,file_id,language,place,relative_path,site_id,site_name,site_key,origin,state) VALUES(22,'a','{}','b','{}',4,'de','beside','Owned (2010)/Owned.de.srt',8,'Second site','k2','fetched','present')`,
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
	const oldCols = `id, created_at, created_by, updated_at, updated_by, name, kind, url, secret_ref, state, pause_reason, paused_until, failures, limits, downloads_today, downloads_reset_at, allow_local_network, priority, machine_made`
	const fkQ = `SELECT "table", "from", "to", on_update, on_delete FROM pragma_foreign_key_list('subtitles') ORDER BY "from"`
	// Every column the table had before 0207, so a column the copy forgets fails here.
	colNames := downloaderRows(t, old.Read(), `SELECT name FROM pragma_table_info('subtitle_sites') ORDER BY cid`)
	var have []string
	for _, c := range colNames {
		have = append(have, c[0].(string))
	}
	if got := strings.Join(have, ", "); got != oldCols {
		t.Fatalf("subtitle_sites columns before 0207 are %q; update this test", got)
	}
	sites := downloaderRows(t, old.Read(), "SELECT "+oldCols+" FROM subtitle_sites ORDER BY id")
	subs := downloaderRows(t, old.Read(), "SELECT * FROM subtitles ORDER BY id")
	fks := downloaderRows(t, old.Read(), fkQ)
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 207)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := downloaderRows(t, s.Read(), "SELECT "+oldCols+" FROM subtitle_sites ORDER BY id"); !reflect.DeepEqual(got, sites) {
		t.Fatalf("a site row changed during the rebuild: %v", got)
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM subtitles ORDER BY id"); !reflect.DeepEqual(got, subs) {
		t.Fatalf("a subtitle lost its site during the rebuild: %v", got)
	}
	if got := downloaderRows(t, s.Read(), fkQ); !reflect.DeepEqual(got, fks) {
		t.Fatalf("subtitles foreign keys changed: %v", got)
	}
	var fk int
	if err := s.Read().QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&fk); err != nil || fk != 0 {
		t.Fatalf("foreign keys after rebuild: %d %v", fk, err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE subtitle_sites SET pause_reason = 'refused', pause_said = '403 Forbidden' WHERE id = 3`)
		return err
	})
	if err != nil {
		t.Fatalf("refused not allowed: %v", err)
	}
	// Names stay one per site.
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO subtitle_sites (created_at, created_by, updated_at, updated_by, name, kind, url) VALUES ('a', '{}', 'b', '{}', 'Old site', 'fake', 'http://x')`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatalf("second site with one name: %v", err)
	}
	// Removing a site still only clears the link on its subtitles.
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM subtitle_sites WHERE id = 8"); return err }); err != nil {
		t.Fatal(err)
	}
	var kept, siteID sql.NullInt64
	if err := s.Read().QueryRow("SELECT site_id FROM subtitles WHERE id = 21").Scan(&kept); err != nil || kept.Int64 != 3 {
		t.Fatalf("subtitle 21 site %v %v", kept, err)
	}
	if err := s.Read().QueryRow("SELECT site_id FROM subtitles WHERE id = 22").Scan(&siteID); err != nil || siteID.Valid {
		t.Fatalf("subtitle 22 site after delete %v %v", siteID, err)
	}
}
