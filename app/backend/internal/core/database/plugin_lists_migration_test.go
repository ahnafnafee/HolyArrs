package database

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
)

// 0229 rebuilds outside_lists to add the plugin_list kind; every saved list,
// its id, its columns and what it already asked for stay as they were.
func TestOutsideListsKeptByPluginListsMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 228)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO library_folders(id,created_at,created_by,updated_at,updated_by,path,kind,label) VALUES(4,'a','{}','b','{}','/movies','movie','Movies')`,
			`INSERT INTO outside_lists(id,created_at,created_by,updated_at,updated_by,name,kind,ref,library_folder_id,enabled,sync_every_hours,last_result,title_kind,make_requests,four_k,four_k_library_folder_id) VALUES(9,'a','{"kind":"user","id":2}','b','{}','Ana top','mdblist_list','ana/top',4,1,24,'{"found":3}','movie',1,'on',4)`,
			`INSERT INTO outside_lists(id,created_at,created_by,updated_at,updated_by,name,kind,ref,library_folder_id) VALUES(12,'c','{}','d','{}','Trending','trakt_list','chart:trending',4)`,
			`INSERT INTO outside_list_asks(list_id,entry_key) VALUES(9,'tmdb:603')`,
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
	colsQ := "SELECT name, type, \"notnull\", dflt_value, pk FROM pragma_table_info('outside_lists') ORDER BY cid"
	cols := downloaderRows(t, old.Read(), colsQ)
	before := downloaderRows(t, old.Read(), "SELECT * FROM outside_lists ORDER BY id")
	asks := downloaderRows(t, old.Read(), "SELECT * FROM outside_list_asks")
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 229)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := downloaderRows(t, s.Read(), colsQ); !reflect.DeepEqual(got, cols) {
		t.Fatalf("columns changed: %v", got)
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM outside_lists ORDER BY id"); !reflect.DeepEqual(got, before) {
		t.Fatal("saved list changed during rebuild")
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM outside_list_asks"); !reflect.DeepEqual(got, asks) || len(got) != 1 {
		t.Fatalf("what a list asked for was lost: %v", got)
	}
	insert := func(id int, kind string) error {
		return s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO outside_lists(id,created_at,created_by,updated_at,updated_by,name,kind,ref,library_folder_id) VALUES(?,'e','{}','f','{}',?,?,'plugin://mdblist/ana/top',4)`, id, kind+" list", kind)
			return err
		})
	}
	if err := insert(13, "plugin_list"); err != nil {
		t.Fatalf("plugin kind refused: %v", err)
	}
	if err := insert(14, "gopher_list"); err == nil {
		t.Fatal("unknown kind taken")
	}
	// Removing a list still removes what it asked for.
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(`DELETE FROM outside_lists WHERE id = 9`); return err }); err != nil {
		t.Fatal(err)
	}
	if got := downloaderRows(t, s.Read(), "SELECT * FROM outside_list_asks"); len(got) != 0 {
		t.Fatalf("asks outlived their list: %v", got)
	}
}
