package arrapi

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// An add with no rootFolderPath goes to the saved Movies and TV default
// folder, as an add in HolyArrs does; a default that is gone is skipped.
func TestFolderByPath_EmptyTakesAddDefault(t *testing.T) {
	ctx := context.Background()
	st := settingsStore(t)
	folder := func(kind string) int64 {
		lf, err := library.AddFolder(ctx, st, library.FolderInput{Path: t.TempDir(), Kind: kind, Label: kind}, nil, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		return lf.ID
	}
	folder("movie")
	folder("show")
	movies, shows := folder("movie"), folder("show")
	radarr, sonarr := &handler{Deps: Deps{Store: st}, side: "radarr"}, &handler{Deps: Deps{Store: st}, side: "sonarr"}
	if id, ok := radarr.folderByPath(ctx, "", 0); !ok || id != 0 {
		t.Fatalf("no default: %d %v, want 0", id, ok)
	}
	defs := library.TitleDefaults{Movie: library.KindDefaults{LibraryFolderID: movies}, Show: library.KindDefaults{LibraryFolderID: shows}}
	if err := library.SetTitleDefaults(ctx, st, defs, []string{"movie_library_folder_id", "show_library_folder_id"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if id, ok := radarr.folderByPath(ctx, " ", 0); !ok || id != movies {
		t.Fatalf("movie: %d %v, want %d", id, ok, movies)
	}
	if id, ok := sonarr.folderByPath(ctx, "", 0); !ok || id != shows {
		t.Fatalf("show: %d %v, want %d", id, ok, shows)
	}
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM library_folders WHERE id = ?", movies)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if id, ok := radarr.folderByPath(ctx, "", 0); !ok || id != 0 {
		t.Fatalf("gone default: %d %v, want 0", id, ok)
	}
}
