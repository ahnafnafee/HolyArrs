package shows

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A show deleted with its files kept, then added again, gets the folder its
// episodes are in, also when the naming setup would call it something else, and
// the scan finds them.
func TestAddAgainUsesTheFolderOfTheDeletedShow(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	lf := addShowFolder(t, s)
	const folder = "Lab.Show.2025"
	ep := filepath.Join(lf.Path, folder, "Season 01", "Lab.Show.S01E01.1080p.WEB.mkv")
	if err := os.MkdirAll(filepath.Dir(ep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ep, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	add := func() int64 {
		t.Helper()
		id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ? AND is_main = 1", id).Scan(&got); err != nil || got != folder {
			t.Errorf("folder %q (%v), want %q", got, err, folder)
		}
		if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = ? AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", mediafiles.SlotInLibrary, id).Scan(&n); err != nil || n != 1 {
			t.Errorf("%d episodes in the Library (%v), want 1", n, err)
		}
		return id
	}
	if _, err := svc.Remove(ctx, add(), library.RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	add()
}
