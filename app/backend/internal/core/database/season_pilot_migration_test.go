package database

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
)

// 0179 re-adds titles.season_choice so a show may keep only its pilot, and
// keeps every title's choice; a choice it does not know is still refused.
func TestSeasonChoiceKeptByPilotMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 178)})
	if err != nil {
		t.Fatal(err)
	}
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for i, c := range []any{"future", "none", nil} {
			if _, err := tx.Exec(`INSERT INTO titles(id,created_at,created_by,updated_at,updated_by,kind,name,sort_name,year,source_ids,metadata_source,why_added,state,season_choice) VALUES(?,'a','{}','b','{}','show','Owned','Owned',2010,'{}','tmdb','by_hand','active',?)`, i+1, c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const q = "SELECT * FROM titles ORDER BY id"
	before := downloaderRows(t, old.Read(), "SELECT id, season_choice FROM titles ORDER BY id")
	count := len(downloaderRows(t, old.Read(), q))
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 179)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := downloaderRows(t, s.Read(), "SELECT id, season_choice FROM titles ORDER BY id"); !reflect.DeepEqual(got, before) || len(downloaderRows(t, s.Read(), q)) != count {
		t.Fatalf("season choices changed: %v, want %v", got, before)
	}
	set := func(c string) error {
		return s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET season_choice = ? WHERE id = 1", c)
			return err
		})
	}
	if err := set("pilot"); err != nil {
		t.Fatalf("pilot refused: %v", err)
	}
	if err := set("first"); err == nil || !strings.Contains(err.Error(), "CHECK") {
		t.Fatalf("unknown choice let in: %v", err)
	}
}
