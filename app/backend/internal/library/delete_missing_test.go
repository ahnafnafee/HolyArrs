package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestRemoveTitleWithAlreadyMissingFileAllowsFolderRemoval(t *testing.T) {
	svc, s, lf, titleID := renameWorld(t)
	putFile(t, s, lf, titleID, "Dune - Part Two (2024)/movie.mkv", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "imported")
	if err := os.RemoveAll(lf.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(lf.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	plan, err := svc.Remove(ctx, titleID, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil {
		t.Fatalf("remove title whose file was deleted outside HolyArrs: %v", err)
	}
	if len(plan.Held) != 0 || len(plan.Kept) != 1 || plan.Kept[0].Why != "kept: the file is not on disk" {
		t.Fatalf("missing file was planned as restorable: %+v", plan)
	}
	if err := DeleteFolder(ctx, s, lf.ID); err != nil {
		t.Fatalf("unused empty folder cannot be removed: %v", err)
	}
}

func TestRemoveTitleWithMissingFileStillHoldsExistingCopies(t *testing.T) {
	svc, s, lf, id, files := deleteWorld(t)
	if err := os.Remove(filepath.Join(lf.Path, filepath.FromSlash(files[0].RelativePath))); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	before := s.WriteCount()
	preview, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if s.WriteCount() != before || len(preview.Held) != 1 || preview.Held[0].FileID != files[1].ID || len(preview.Kept) != 2 {
		t.Fatalf("preview %+v", preview)
	}
	plan, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Held) != 1 || plan.Held[0].FileID != files[1].ID || !onDisk(lf, plan.Held[0].To) || !onDisk(lf, files[2].RelativePath) {
		t.Fatalf("existing copies mishandled: %+v", plan)
	}
	held, err := svc.HeldFiles(ctx, 0)
	if err != nil || len(held) != 1 || held[0].ID != files[1].ID {
		t.Fatalf("restorable copies %v %v", held, err)
	}
}

func TestRemoveTitleDoesNotTreatUnavailableFolderAsMissingFiles(t *testing.T) {
	svc, s, lf, id, _ := deleteWorld(t)
	if err := os.RemoveAll(lf.Path); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	plan, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err == nil || plan.Applied {
		t.Fatalf("unavailable folder was treated as empty: %+v %v", plan, err)
	}
	if err := DeleteFolder(ctx, s, lf.ID); !errors.Is(err, ErrFolderInUse) {
		t.Fatalf("title's folder reference lost: %v", err)
	}
}

func TestRemoveTitleKeepsBrokenLinksRestorable(t *testing.T) {
	svc, _, lf, id := renameWorld(t)
	f := putFile(t, svc.Store, lf, id, "Dune - Part Two (2024)/movie.mkv", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "imported")
	from := filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
	if err := os.Remove(from); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "unavailable.mkv")
	if err := os.Symlink(target, from); err != nil {
		t.Skip(err)
	}
	plan, err := svc.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Held) != 1 {
		t.Fatalf("broken link was mistaken for an absent file: %+v", plan)
	}
	if got, err := os.Readlink(filepath.Join(lf.Path, filepath.FromSlash(plan.Held[0].To))); err != nil || got != target {
		t.Fatalf("held link %q %v", got, err)
	}
}
