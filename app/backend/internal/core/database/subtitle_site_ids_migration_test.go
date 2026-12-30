package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

// 0244 gives saved and turned-down subdl subtitles, and the translations made
// from them, the short id a search gives now. Everything else stays.
func TestSubtitleSiteIDsMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	old, err := Open(dir, Options{MainMigrations: upTo(t, 243)})
	if err != nil {
		t.Fatal(err)
	}
	const long = "3197-3290.zip?api_key=made-up&x=1"
	keys := map[string]string{ // saved before, and what it is after
		long:                              "3197-3290",
		"3197-3291.zip?x=1&api_key=other": "3197-3291",
		"3197-3292?api_key=made-up":       "3197-3292",
		"3197-3293":                       "3197-3293",
		"a.zip?b":                         "a.zip?b",
		"what?":                           "what?",
		"?api_key=made-up":                "?api_key=made-up",
		"":                                "",
	}
	jobs := map[int]string{
		1: `{"language":"lv","site_id":2,"site_key":"3197-3290.zip?api_key=made-up\u0026x=1","site_link":"/subtitle/3197-3290.zip?api_key=made-up\u0026x=1","site_score":90}`,
		2: `{"language":"lv","source":"beside","path":"a?api_key=b.srt"}`,
		3: `{"site_key":"77","site_link":"/77?token=1"}`,
		4: `not json api_key=`,
		5: `null`,
	}
	const at, by = "2026-12-01T00:00:00.000000000Z", `{"kind":"system"}`
	err = old.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO titles (id, created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added)
				VALUES (1, 'c', '{}', 'u', '{}', 'movie', 'T', 't', 'tmdb', 'by_hand')`,
			`INSERT INTO library_folders (id, created_at, created_by, updated_at, updated_by, path, kind, label)
				VALUES (1, 'c', '{}', 'u', '{}', '/m', 'movie', 'M')`,
			`INSERT INTO versions (id, created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
				SELECT 1, 'c', '{}', 'u', '{}', 1, 'HD', min(id), 1, 'T', 1 FROM pick_rules`,
			`INSERT INTO files (id, created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by)
				VALUES (1, 'c', '{}', 'u', '{}', 1, 'a.mkv', 'c', 'found', 'none'), (2, 'c', '{}', 'u', '{}', 1, 'b.mkv', 'c', 'found', 'none')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		n := 0
		for k := range keys {
			n++
			if _, err := tx.Exec(`INSERT INTO subtitles (id, created_at, created_by, updated_at, updated_by, file_id, language, place, relative_path, site_name, site_key, origin, state)
				VALUES (?, ?, ?, ?, ?, 1, 'en', 'beside', ?, 'subdl', ?, 'fetched', 'present')`, n, at, by, at, by, k, k); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO subtitle_turned_down (created_at, created_by, updated_at, updated_by, file_id, site_name, site_key)
				VALUES (?, ?, ?, ?, 1, 'subdl', ?)`, at, by, at, by, k); err != nil {
				return err
			}
		}
		// The same subtitle turned down three times: with the short id, and
		// with two different links behind it.
		for _, k := range []string{"9", "9.zip?api_key=a", "9.zip?api_key=b"} {
			if _, err := tx.Exec(`INSERT INTO subtitle_turned_down (created_at, created_by, updated_at, updated_by, file_id, site_name, site_key)
				VALUES (?, ?, ?, ?, 2, 'my subdl', ?)`, at, by, at, by, k); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO subtitle_saves (id, created_at, file_id, relative_path, row) VALUES
			(1, 'c', 2, 'b.en.srt', '{"site":"subdl","site_key":"3197-3290.zip?api_key=made-up\u0026x=1","_new_proof":"p"}'),
			(2, 'c', 2, 'c.en.srt', '{"site_key":"77"}'), (3, 'c', 2, 'd.en.srt', 'not json')`); err != nil {
			return err
		}
		for id, p := range jobs {
			if _, err := tx.Exec(`INSERT INTO jobs (id, created_at, created_by, updated_at, updated_by, kind, params, state, run_after, asked_by)
				VALUES (?, ?, ?, ?, ?, 'subtitle_translate', ?, 'done', ?, ?)`, id, at, by, at, by, p, at, by); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(dir, Options{MainMigrations: upTo(t, 244)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for k, want := range keys {
		var got string
		if err := s.Read().QueryRow("SELECT site_key FROM subtitles WHERE relative_path = ?", k).Scan(&got); err != nil || got != want {
			t.Errorf("saved %q: %q (%v), want %q", k, got, err, want)
		}
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM subtitle_turned_down WHERE file_id = 1 AND site_key = ?", want).Scan(&n); err != nil || n != 1 {
			t.Errorf("turned down %q: %d rows as %q (%v)", k, n, want, err)
		}
	}
	var n, short int
	if err := s.Read().QueryRow("SELECT count(*), sum(site_key = '9') FROM subtitle_turned_down WHERE file_id = 2").Scan(&n, &short); err != nil || n != 1 || short != 1 {
		t.Errorf("the same one turned down three times: %d rows, %d short (%v)", n, short, err)
	}
	for id, want := range map[int]string{1: `{"site":"subdl","site_key":"3197-3290","_new_proof":"p"}`, 2: `{"site_key":"77"}`, 3: "not json"} {
		var got string
		if err := s.Read().QueryRow("SELECT row FROM subtitle_saves WHERE id = ?", id).Scan(&got); err != nil || got != want {
			t.Errorf("cut-off save %d: %s (%v), want %s", id, got, err, want)
		}
	}
	for id, was := range jobs {
		var got string
		if err := s.Read().QueryRow("SELECT params FROM jobs WHERE id = ?", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if id != 1 {
			if got != was {
				t.Errorf("job %d changed: %s", id, got)
			}
			continue
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(got), &p); err != nil || strings.Contains(got, "made-up") || p["site_key"] != "3197-3290" ||
			p["site_link"] != "/subtitle/3197-3290.zip" || p["language"] != "lv" || p["site_id"] != 2.0 || p["site_score"] != 90.0 {
			t.Errorf("job 1: %s (%v)", got, err)
		}
	}
}
