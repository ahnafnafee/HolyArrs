package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A held file that is a link can be restored too, so it keeps the folder.
func TestDeleteFolderKeepsHeldLinks(t *testing.T) {
	svc, s, lf, id, _ := deleteWorld(t)
	ctx := context.Background()
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	held, err := svc.HeldFiles(ctx, 0)
	if err != nil || len(held) == 0 {
		t.Fatalf("held %v %v", held, err)
	}
	// turn every held file into a link to a file outside the folder
	target := filepath.Join(t.TempDir(), "real.mkv")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := 0
	filepath.Walk(filepath.Join(lf.Path, importer.HoldingDir), func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			os.Remove(p)
			if os.Symlink(target, p) != nil {
				t.Skip("symlinks not available")
			}
			n++
		}
		return nil
	})
	if n == 0 {
		t.Skip("no held file found on disk")
	}
	if err := DeleteFolder(ctx, s, lf.ID); !errors.Is(err, ErrFolderHeld) {
		t.Fatalf("err = %v, want ErrFolderHeld for held links", err)
	}
}
