package requests

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// With no request folder, an approved ask lands in the saved Movies and TV
// default folder, as a title added by hand does; a request folder wins.
func TestApproveFallsBackToAddDefaultFolder(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	movies, shows := personFolder(t, r, "movie", "Default movies"), personFolder(t, r, "show", "Default shows")
	asked := personFolder(t, r, "movie", "Request movies")
	var rules int64
	if err := r.st.Read().QueryRow("SELECT id FROM pick_rules WHERE name != '4K' ORDER BY id DESC LIMIT 1").Scan(&rules); err != nil {
		t.Fatal(err)
	}
	defs := library.TitleDefaults{Movie: library.KindDefaults{LibraryFolderID: movies, PickRulesID: rules}, Show: library.KindDefaults{LibraryFolderID: shows}}
	if err := library.SetTitleDefaults(ctx, r.st, defs, []string{"movie_library_folder_id", "movie_pick_rules_id", "show_library_folder_id"}, domain.System); err != nil {
		t.Fatal(err)
	}
	var lastRules int64
	folderOf := func(res Result, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		a, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		c := copies(t, r, *a.TitleID)[0]
		lastRules = c.rules
		return c.folder
	}
	if f := folderOf(r.svc.Ask(ctx, r.ana, "900002")); f != movies || lastRules != rules {
		t.Fatalf("movie in folder %d rules %d, want add defaults %d / %d", f, lastRules, movies, rules)
	}
	if f := folderOf(r.svc.AskShow(ctx, r.ana, "tmdb:100", nil)); f != shows {
		t.Fatalf("show in folder %d, want add default %d", f, shows)
	}
	// A 4K ask keeps its old pick, not the default folder.
	res, err := r.svc.Ask4K(ctx, r.bo, "693134")
	if f := folderOf(res, err); f == movies {
		t.Fatalf("4K ask went to the add default folder")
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
		t.Fatalf("movie in folder %d, want request folder %d", f, asked)
	}
}
