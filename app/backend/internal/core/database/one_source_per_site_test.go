package database

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// 0189 folds the shows and movies copies Prowlarr made of one site into one
// Source with both kinds, settings, results and call record, and leaves a
// pair a person set up differently.
func TestOneSourcePerSiteMigration(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 188)})
	if err != nil {
		t.Fatal(err)
	}
	body := func(name string) string { return fmt.Sprintf(`{\"name\":\"%s\"}`, name) }
	err = old.Write(context.Background(), func(tx *sql.Tx) error {
		prio := func(id int) int { return map[int]int{9: 10}[id] + 25 }
		add := func(id int, name, url, side, sent, kinds, cats, limits, state string) error {
			_, err := tx.Exec(`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url,secret_ref,kinds,categories,limits,state,priority,extra)
				VALUES(?,'t','{}','t','{}',?,'torrent','torznab',?,?,?,?,?,?,?,?)`, id, name, url, id, kinds, cats, limits, state, prio(id),
				fmt.Sprintf(`{"old_app":"%s","old_app_indexer":"%s","old_app_name":"%s"}`, side, body(sent), name))
			return err
		}
		for id := 1; id <= 9; id++ {
			if _, err := tx.Exec(`INSERT INTO secrets(id,created_at,created_by,updated_at,updated_by,kind,value) VALUES(?,'t','{}','t','{}','source_api_key','v1:synthetic')`, id); err != nil {
				return err
			}
		}
		for _, err := range []error{
			// The movies copy came first here, so it holds the plain name's id.
			add(1, "A (Prowlarr) (movies)", "http://p/1/api", "radarr", "A (Prowlarr)", `["movie"]`, `{"movie":[2000]}`, `{"seed_goal":{"minutes":60}}`, "enabled"),
			add(2, "A (Prowlarr)", "http://p/1/api", "sonarr", "A (Prowlarr)", `["tv"]`, `{"tv":[5000]}`, `{"seed_goal":{"minutes":60,"pack_minutes":240}}`, "paused"),
			add(3, "B (Prowlarr)", "http://p/2/api", "sonarr", "B (Prowlarr)", `["tv"]`, `{"tv":[5000]}`, `{}`, "enabled"),
			add(4, "B (Prowlarr) (movies)", "http://p/2/api", "radarr", "B (Prowlarr)", `["movie"]`, `{"movie":[2000]}`, `{}`, "disabled"),
			add(5, "C (Prowlarr)", "http://p/3/api", "sonarr", "C (Prowlarr)", `["tv"]`, `{"tv":[5000]}`, `{}`, "enabled"),
			add(6, "C (Prowlarr) (movies)", "http://p/3/api", "radarr", "C (Prowlarr)", `["movie"]`, `{"movie":[2000]}`, `{}`, "enabled"),
			add(7, "C (Prowlarr) (music)", "http://p/3/api", "lidarr", "C (Prowlarr)", `["music"]`, `{"music":[3000]}`, `{}`, "enabled"),
			add(8, "D (Prowlarr)", "http://p/4/api", "sonarr", "D (Prowlarr)", `["tv"]`, `{"tv":[5000]}`, `{}`, "enabled"),
			add(9, "D (Prowlarr) (movies)", "http://p/4/api", "radarr", "D (Prowlarr)", `["movie"]`, `{"movie":[2000]}`, `{}`, "enabled"),
		} {
			if err != nil {
				return err
			}
		}
		for _, id := range []int{1, 2} {
			if _, err := tx.Exec(`INSERT INTO source_calls(source_id,at,op,ok,ms) VALUES(?,'t','search',1,5)`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO releases(created_at,created_by,updated_at,updated_by,source_id,name,link_ref,protocol,size,found_by) VALUES('t','{}','t','{}',?,'r','l','torrent',1,'feed')`, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()
	s, err := Open(dir, Options{MainMigrations: upTo(t, 189)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows := func(query string) string {
		t.Helper()
		r, err := s.Read().Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		out := ""
		for r.Next() {
			var v string
			if err := r.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out += v + ";"
		}
		return out
	}
	for _, c := range []struct{ query, want string }{
		{"SELECT id||' '||name FROM sources ORDER BY id", "1 A (Prowlarr);3 B (Prowlarr);4 B (Prowlarr) (movies);5 C (Prowlarr);8 D (Prowlarr);9 D (Prowlarr) (movies);"},
		{"SELECT kinds||' '||categories||' '||limits||' '||priority||' '||state||' '||secret_ref FROM sources WHERE id = 1",
			`["movie","tv"] {"movie":[2000],"tv":[5000]} {"seed_goal":{"minutes":60,"pack_minutes":240}} 25 paused 1;`},
		{"SELECT json_extract(extra,'$.old_app')||' '||json_extract(extra,'$.old_app_id_sonarr')||' '||json_extract(extra,'$.old_app_merged')||' '||json_extract(extra,'$.old_app_name')||' '||json_extract(json_extract(extra,'$.old_app_sonarr'),'$.name') FROM sources WHERE id = 1",
			"radarr 2 2 A (Prowlarr) A (Prowlarr);"},
		{"SELECT kinds||' '||json_extract(extra,'$.old_app_id_radarr')||' '||json_extract(extra,'$.old_app_id_lidarr')||' '||json_extract(extra,'$.old_app_merged') FROM sources WHERE id = 5",
			`["movie","music","tv"] 6 7 6,7;`},
		{"SELECT count(*) FROM sqlite_master WHERE name = 'source_merges'", "0;"},
		{"SELECT source_id FROM releases", "1;1;"},
		{"SELECT source_id FROM source_calls", "1;1;"},
		{"SELECT id FROM secrets ORDER BY id", "1;3;4;5;8;9;"},
		{"SELECT count(*) FROM sources WHERE json_extract(extra,'$.old_app_indexer') IS NOT NULL", "0;"},
	} {
		if got := rows(c.query); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.query, got, c.want)
		}
	}
}
