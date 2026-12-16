package requests

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// An approved ask lands in the folder set on its Pick rules, before the Movies
// and TV default; a request folder stands before both.
func TestApproveUsesPickRulesFolder(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	def := personFolder(t, r, "movie", "Default movies")
	movies, shows := personFolder(t, r, "movie", "Rules movies"), personFolder(t, r, "show", "Rules shows")
	fourK := personFolder(t, r, "movie", "4K movies")
	asked := personFolder(t, r, "movie", "Request movies")
	var rules, rules4K int64
	if err := r.st.Read().QueryRow("SELECT id FROM pick_rules WHERE name != '4K' ORDER BY id DESC LIMIT 1").Scan(&rules); err != nil {
		t.Fatal(err)
	}
	if err := r.st.Read().QueryRow("SELECT id FROM pick_rules WHERE name = '4K'").Scan(&rules4K); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		rules  int64
		kind   string
		folder int64
	}{{rules, "movie", movies}, {rules, "show", shows}, {rules4K, "movie", fourK}} {
		if err := r.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO pick_rules_folders (pick_rules_id, kind, library_folder_id) VALUES (?, ?, ?)", q.rules, q.kind, q.folder)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	defs := library.TitleDefaults{Movie: library.KindDefaults{LibraryFolderID: def, PickRulesID: rules}, Show: library.KindDefaults{PickRulesID: rules}}
	if err := library.SetTitleDefaults(ctx, r.st, defs, []string{"movie_library_folder_id", "movie_pick_rules_id", "show_pick_rules_id"}, domain.System); err != nil {
		t.Fatal(err)
	}
	folderOf := func(res Result, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		a, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		cs := copies(t, r, *a.TitleID)
		return cs[len(cs)-1].folder
	}
	if f := folderOf(r.svc.Ask(ctx, r.ana, "900002")); f != movies {
		t.Fatalf("movie in folder %d, want the Pick rules folder %d", f, movies)
	}
	if f := folderOf(r.svc.AskShow(ctx, r.ana, "tmdb:100", nil)); f != shows {
		t.Fatalf("show in folder %d, want the Pick rules folder %d", f, shows)
	}
	if f := folderOf(r.svc.Ask4K(ctx, r.bo, "693134")); f != fourK {
		t.Fatalf("4K movie in folder %d, want the 4K rules folder %d", f, fourK)
	}
	set, err := ReadSettings(ctx, r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	set.LibraryFolderID = asked
	if err := SaveSettings(ctx, r.st, set, domain.System); err != nil {
		t.Fatal(err)
	}
	if f := folderOf(r.svc.Ask(ctx, r.ana, "900003")); f != asked {
		t.Fatalf("movie in folder %d, want the request folder %d", f, asked)
	}
}
