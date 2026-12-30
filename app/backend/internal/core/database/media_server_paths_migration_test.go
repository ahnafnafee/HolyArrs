package database

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestMediaServerPathMappingsMigration(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 240)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO media_servers(created_at,created_by,updated_at,updated_by,name,kind,url,path_from,path_to) VALUES
			('a','{}','b','{}','Mapped','silo','http://silo','/movies','/films'),
			('a','{}','b','{}','Local','plex','http://plex','','')`)
		return err
	})
	if closeErr := old.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, Options{MainMigrations: upTo(t, 241)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := downloaderRows(t, s.Read(), "SELECT name,path_from,path_to,extra_path_mappings FROM media_servers ORDER BY name")
	want := [][]any{{"Local", "", "", "[]"}, {"Mapped", "/movies", "/films", "[]"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("migrated rows %v, want %v", got, want)
	}
}
