package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestRelinkFolder: a movie whose folder was renamed on disk is pointed at
// the new folder; its file follows and is present again. A name that is not
// a folder in the Library folder, a path that leaves it, another title's
// folder and the same name all change nothing.
func TestRelinkFolder(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	a, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	b, err := AddMovie(ctx, s, future, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vA, vB := versionsOf(t, s, a)[0], versionsOf(t, s, b)[0]
	put := func(rel string) {
		p := filepath.Join(lf.Path, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("video bytes"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rel := vA.FolderName + "/Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP.mkv"
	put(rel)
	put(vB.FolderName + "/The.Lantern.Keepers.2027.mkv")
	put(vB.FolderName + "/Extras/x.mkv")
	put("Group/" + vB.FolderName + "/y.mkv")
	if _, err := svc.AdoptMovieCopy(ctx, a, vA.ID, CopyAdoption{RelativePath: rel}, domain.System); err != nil {
		t.Fatal(err)
	}
	// The person renames the folder outside HolyArrs.
	if err := os.Rename(filepath.Join(lf.Path, vA.FolderName), filepath.Join(lf.Path, "Dune Part Two")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(ctx, a, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, s, "files WHERE state = 'missing'"); got != 1 {
		t.Fatalf("%d missing files before relinking, want 1", got)
	}
	for name, c := range map[string]string{
		"no such folder":      "Nothing There",
		"escape":              "../" + filepath.Base(lf.Path),
		"absolute":            lf.Path,
		"empty":               "  ",
		"another title's":     vB.FolderName,
		"another's, any case": strings.ToUpper(vB.FolderName),
		"inside another's":    vB.FolderName + "/Extras",
	} {
		if _, err := svc.RelinkFolder(ctx, a, vA.ID, c, domain.System); !errors.Is(err, ErrCopyChoice) {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
	// B now lives in a group folder; that folder holds B, so A may not take it.
	if _, err := svc.RelinkFolder(ctx, b, vB.ID, "Group/"+vB.FolderName, domain.System); err != nil {
		t.Fatalf("relink B into a group folder: %v", err)
	}
	if _, err := svc.RelinkFolder(ctx, a, vA.ID, "Group", domain.System); !errors.Is(err, ErrCopyChoice) {
		t.Errorf("a folder holding another title's: %v, want a refusal", err)
	}
	if _, err := svc.RelinkFolder(ctx, b, vA.ID, "Dune Part Two", domain.System); err == nil {
		t.Error("a Version of another title was relinked")
	}
	if got := versionsOf(t, s, a)[0].FolderName; got != vA.FolderName {
		t.Fatalf("a refused relink changed the folder to %q", got)
	}

	// The folders offered: only the renamed one holds the missing file and is
	// free. Group holds the file too, but also B's folder; an empty folder
	// with a like name is not offered while files are missing.
	put("Group/Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP.mkv")
	if err := os.MkdirAll(filepath.Join(lf.Path, "Dune Part Two Extras"), 0o755); err != nil {
		t.Fatal(err)
	}
	cands, missing, err := svc.RelinkCandidates(ctx, a, vA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if missing != 1 || len(cands) != 1 || cands[0] != (RelinkCandidate{Folder: "Dune Part Two", Found: 1}) {
		t.Errorf("candidates %+v (missing %d), want only Dune Part Two with 1 file", cands, missing)
	}

	res, err := svc.RelinkFolder(ctx, a, vA.ID, " Dune Part Two/ ", domain.System)
	if err != nil {
		t.Fatalf("relink: %v", err)
	}
	if res.Back != 1 {
		t.Errorf("rescan %+v, want the file back", res)
	}
	if got := versionsOf(t, s, a)[0].FolderName; got != "Dune Part Two" {
		t.Errorf("folder %q", got)
	}
	var path, state string
	if err := s.Read().QueryRow("SELECT relative_path, state FROM files").Scan(&path, &state); err != nil {
		t.Fatal(err)
	}
	if path != "Dune Part Two/Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP.mkv" || state != "present" {
		t.Errorf("file %q %q", path, state)
	}
	// Nothing missing any more: no folder holds a missing file, so none is
	// offered; a Version without a file is offered folders by name.
	if cands, missing, err := svc.RelinkCandidates(ctx, a, vA.ID); err != nil || missing != 0 || len(cands) != 1 || cands[0].Folder != "Dune Part Two Extras" {
		t.Errorf("after relink: %+v %d %v, want the like-named folder only", cands, missing, err)
	}
	// Twice: the same folder again changes nothing.
	if _, err := svc.RelinkFolder(ctx, a, vA.ID, "Dune Part Two", domain.System); err != nil {
		t.Errorf("relinking to the same folder: %v", err)
	}
}
