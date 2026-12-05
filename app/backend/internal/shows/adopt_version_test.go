package shows

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestAdoptSecondShowFolderAsVersion: a show already brought in from one
// Library folder comes in from a second one as another Version named after
// that folder, with its episode files linked where they are.
func TestAdoptSecondShowFolderAsVersion(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	main := addShowFolder(t, s)
	other, err := library.AddFolder(ctx, s, library.FolderInput{Path: t.TempDir(), Kind: "show", Label: "Shows Remux"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(main.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.WEB-DL.mkv"), "a")
	writeFile(t, filepath.Join(other.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.Remux.mkv"), "r")
	writeFile(t, filepath.Join(other.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E02.1080p.Remux.mkv"), "r")
	res, _ := svc.Adopt(ctx, main.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	id := res[0].TitleID
	p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, other.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Lab Show (2025)"]; c.Status != "version" || c.Version != "Shows Remux" || c.TitleID != id {
		t.Fatalf("scan %+v", c)
	}
	res, _ = svc.Adopt(ctx, other.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if res[0].Error != "" || res[0].TitleID != id {
		t.Fatalf("adopt %+v", res)
	}
	vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ? ORDER BY id", id)
	if len(vs) != 2 || vs[1].Label != "Shows Remux" || vs[1].FourK || vs[1].LibraryFolderID != other.ID {
		t.Fatalf("versions %+v", vs)
	}
	linked, _ := database.Select[mediafiles.Slot](ctx, s.Read(), "slots", "version_id = ? AND file_id IS NOT NULL", vs[1].ID)
	if len(linked) != 2 {
		t.Fatalf("linked episodes %+v", linked)
	}
}
