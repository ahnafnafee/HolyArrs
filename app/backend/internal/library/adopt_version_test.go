package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestAdoptSecondFolderAsVersion: a movie already brought in from one
// Library folder is offered from a second one as another Version, labelled
// 4K on 4K Pick rules, and adopting it links its file in place. Scanning
// again skips it.
func TestAdoptSecondFolderAsVersion(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	main := addFolder(t, s)
	pr4k := fourKRules(t, s)
	uhd, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Movies 4K", DefaultPickRules: &pr4k}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(main.Path, "Heat (1995)", "Heat.1995.1080p.BluRay.mkv"), "h")
	writeFile(t, filepath.Join(uhd.Path, "Heat (1995)", "Heat.1995.2160p.UHD.BluRay.mkv"), "u")
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	plan, err := PlanAdopt(ctx, s.Read(), adoptTMDB, uhd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(plan)["Heat (1995)"]; c.Status != "version" || c.Version != "4K" || c.TitleID != id {
		t.Fatalf("scan %+v", c)
	}
	res, _ = svc.Adopt(ctx, uhd.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if res[0].Error != "" || res[0].TitleID != id {
		t.Fatalf("adopt %+v", res)
	}
	vs := versionsOf(t, s, id)
	if len(vs) != 2 || vs[1].Label != "4K" || !vs[1].FourK || vs[1].LibraryFolderID != uhd.ID || vs[1].FolderName != "Heat (1995)" || vs[1].PickRulesID != pr4k {
		t.Fatalf("versions %+v", vs)
	}
	if sl := slotsOf(t, s, id); len(sl) != 2 || sl[1].FileID == nil {
		t.Fatalf("slots %+v", sl)
	}
	plan, _ = PlanAdopt(ctx, s.Read(), adoptTMDB, uhd.ID)
	if c := byFolder(plan)["Heat (1995)"]; c.Status != "in_library" {
		t.Fatalf("second scan %+v", c)
	}
	// Another folder in a Library folder that has a Version already stays out.
	writeFile(t, filepath.Join(uhd.Path, "Heat 1995 copy", "Heat.1995.2160p.mkv"), "c")
	res, _ = svc.Adopt(ctx, uhd.ID, []AdoptChoice{{Folder: "Heat 1995 copy", TMDB: "949"}}, domain.System)
	if !strings.Contains(res[0].Error, "Heat is already in the Library") || len(versionsOf(t, s, id)) != 2 {
		t.Fatalf("same folder %+v", res)
	}
}
