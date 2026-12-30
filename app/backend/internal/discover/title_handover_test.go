package discover

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

// One title's page says which Version takes over from the main one, for a
// movie and a show alike, and says nothing while main holds a file.
func TestTitleViewHandsMainTo(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	const at, who = "2026-01-01T00:00:00Z", `{"kind":"system"}`
	ex := func(q string, a ...any) int64 {
		t.Helper()
		var id int64
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			r, err := tx.Exec(q, a...)
			if err == nil {
				id, err = r.LastInsertId()
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var pick int64
	if err := s.Read().QueryRow("SELECT id FROM pick_rules LIMIT 1").Scan(&pick); err != nil {
		t.Fatal(err)
	}
	h := &ViewHandlers{Store: s, Asks: &requests.Service{Store: s}}
	for _, kind := range []string{"movie", "show"} {
		lf := ex(`INSERT INTO library_folders (kind,label,path,created_at,created_by,updated_at,updated_by) VALUES (?,?,?,?,?,?,?)`, kind, kind, "/"+kind, at, who, at, who)
		id := ex(`INSERT INTO titles (kind,name,sort_name,state,metadata_source,why_added,source_ids,created_at,created_by,updated_at,updated_by) VALUES (?,'X','X','active','tmdb','by_hand','{}',?,?,?,?)`, kind, at, who, at, who)
		vids := []int64{}
		for i, label := range []string{"Main", "4K"} {
			vids = append(vids, ex(`INSERT INTO versions (title_id,label,is_main,pick_rules_id,library_folder_id,folder_name,created_at,created_by,updated_at,updated_by) VALUES (?,?,?,?,?,?,?,?,?,?)`, id, label, i == 0, pick, lf, label, at, who, at, who))
		}
		says := func(want int64, when string) {
			t.Helper()
			var title mediafiles.Title
			if err := database.Get(ctx, s.Read(), "titles", id, &title); err != nil {
				t.Fatal(err)
			}
			v, err := h.View(ctx, title)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.Versions) != 2 || v.Versions[0].HandsMainTo != want || v.Versions[1].HandsMainTo != 0 {
				t.Fatalf("%s, %s: %+v", kind, when, v.Versions)
			}
		}
		says(vids[1], "no files")
		f := ex(`INSERT INTO files (version_id,relative_path,size,role,state,origin,placed_by,added_at,created_at,created_by,updated_at,updated_by) VALUES (?,'a.mkv',1,'main','present','imported','move',?,?,?,?,?)`, vids[0], at, at, who, at, who)
		says(0, "main holds a file")
		ex("UPDATE files SET state = 'gone', relative_path = '.holyarrs-replaced/2026-01-01/a.mkv' WHERE id = ?", f)
		says(vids[1], "its file was deleted")
		// Lists leave it out: they would ask once per title.
		list, err := WithTitleFacts(ctx, s.Read(), mediafiles.TitleSelection{})
		if err != nil {
			t.Fatal(err)
		}
		var title mediafiles.Title
		if err := database.Get(ctx, s.Read(), "titles", id, &title); err != nil {
			t.Fatal(err)
		}
		if v, err := h.View(list, title); err != nil || len(v.Versions) != 2 || v.Versions[0].HandsMainTo != 0 {
			t.Fatalf("%s in a list: %+v %v", kind, v.Versions, err)
		}
	}
}
