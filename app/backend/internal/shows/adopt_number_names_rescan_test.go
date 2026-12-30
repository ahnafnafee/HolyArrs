package shows

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A file an earlier scan left in Leftovers over a stand-in name (#2967) is
// placed by the next Rescan, where it lies.
func TestRescanPlacesEarlierNumberNameLeftover(t *testing.T) {
	svc, s, titleID, dlID, scene := stuckOnDownload(t, "downloading")
	var root string
	if err := s.Read().QueryRow("SELECT path FROM library_folders").Scan(&root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(scene))); err != nil {
		t.Fatal(err)
	}
	// TMDB calls S02E03 "TBA" in the lab show: the file carries that name.
	rel := "Lab Show (2025)/Season 2/Lab Show - S02E03 - TBA WEBDL-1080p.mkv"
	writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), "named after the stand-in")
	origin := func() (o string) {
		_ = s.Read().QueryRow("SELECT origin FROM files WHERE relative_path = ?", rel).Scan(&o)
		return o
	}
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	if got := origin(); got != "found" {
		t.Fatalf("while downloading: origin %q, want found", got)
	}
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET state = 'finished' WHERE id = ?", dlID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	ep := episodes(t, s, titleID)["S02E03"]
	if got := origin(); got != "adopted" || ep.State != mediafiles.SlotInLibrary && ep.State != mediafiles.SlotBetterWanted {
		t.Fatalf("after: origin %q, episode %+v", got, ep)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("the file moved or is gone: %v", err)
	}
}
