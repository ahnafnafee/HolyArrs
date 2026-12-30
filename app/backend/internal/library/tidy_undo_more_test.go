package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Undo is offered only for the files it would put back: an adopted movie's
// files are left out of the count, and are in it again once it leaves the Library.
func TestTidyCountsOnlyWhatUndoPutsBack(t *testing.T) {
	svc, s, lf, title := tidied(t, "Heat (1995).mkv", "Heat (1995).nfo")
	ctx := context.Background()
	left := func(want int) {
		t.Helper()
		if p, err := PlanTidy(ctx, s.Read(), lf.ID); err != nil || p.UndoFiles != want {
			t.Fatalf("undo offers %d files, not %d: %v", p.UndoFiles, want, err)
		}
	}
	left(1)
	if res, err := UndoTidy(ctx, s, lf.ID, domain.System); err != nil || res.Moved != 1 {
		t.Fatalf("undo %+v %v", res, err)
	}
	left(0)
	if _, err := svc.Remove(ctx, title, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	left(2)
}

// A tidied folder that is not there is not offered: it has another name or its
// drive is off, and only the person can tell. Nothing else is touched, and
// Undo is offered again once the folder is back, however often it was tried.
func TestTidyOffersAnAbsentFolderOnceItIsBack(t *testing.T) {
	_, s, lf, _ := tidied(t, "Heat (1995).mkv", "Ronin (1998).mkv")
	ctx := context.Background()
	dir, other := filepath.Join(lf.Path, "Ronin (1998)"), filepath.Join(lf.Path, "Ronin")
	if err := os.Rename(dir, other); err != nil {
		t.Fatal(err)
	}
	offered := func(want int) {
		t.Helper()
		if p, err := PlanTidy(ctx, s.Read(), lf.ID); err != nil || p.UndoFiles != want {
			t.Fatalf("undo offers %d files, not %d: %v", p.UndoFiles, want, err)
		}
	}
	offered(1)
	for _, moved := range []int{1, 0} {
		res, err := UndoTidy(ctx, s, lf.ID, domain.System)
		if err != nil || res.Moved != moved || failedWhy(res)["Ronin (1998)/Ronin (1998).mkv"] != tidyNoFolder {
			t.Fatalf("undo %+v %v", res, err)
		}
		offered(0)
	}
	if !exists(filepath.Join(other, "Ronin (1998).mkv")) {
		t.Fatal("undo touched the renamed folder")
	}
	if err := os.Rename(other, dir); err != nil {
		t.Fatal(err)
	}
	offered(1)
	if res, err := UndoTidy(ctx, s, lf.ID, domain.System); err != nil || res.Moved != 1 || !exists(filepath.Join(lf.Path, "Ronin (1998).mkv")) {
		t.Fatalf("undo once it is back %+v %v", res, err)
	}
}

// A tidy or an undo may move a file between the scan and its adoption. The
// Library then takes in nothing, not a path where no file is.
func TestAdoptRefusesAFileThatMovedAway(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	gone := &Adoption{FolderName: "Dune (2021)", File: "Dune (2021)/Dune (2021).mkv"}
	_, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, Adopt: gone}, nil, now, domain.System)
	if !errors.Is(err, errAdoptMoved) {
		t.Fatalf("adopted a file that is not there: %v", err)
	}
	var n int
	if err := s.Read().QueryRowContext(ctx, "SELECT count(*) FROM titles").Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d titles %v", n, err)
	}
}
