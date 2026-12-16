package shows

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func savePattern(t *testing.T, svc *Service, pattern string) {
	t.Helper()
	ctx := context.Background()
	ns, _ := mediafiles.ReadNaming(ctx, svc.Store.Read())
	ns.ShowFolderPattern = pattern
	if err := mediafiles.PutNamingSettings(ctx, svc.Store, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := library.RepointMissingFolders(ctx, svc.Store, ns, 0); err != nil {
		t.Fatal(err)
	}
}

// A title whose stored folder is not on disk follows a new folder pattern
// and finds the folder named by it (#1178).
func TestPatternChangeRepointsMissingFolder(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	savePattern(t, svc, "{title} {year}")
	writeFile(t, filepath.Join(lf.Path, "Lab Show 2025", "Season 1", "Lab.Show.S01E01.mkv"), "x")
	r, err := svc.Rescan(ctx, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var folder string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&folder)
	if r.Found == 0 || folder != "Lab Show 2025" {
		t.Fatalf("found %d, folder %q", r.Found, folder)
	}
}

// A folder that exists keeps its name, and one that is not there yet takes
// the new pattern.
func TestPatternChangeKeepsExistingFolder(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var old string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&old)
	if err := os.MkdirAll(filepath.Join(lf.Path, old), 0o755); err != nil {
		t.Fatal(err)
	}
	savePattern(t, svc, "{title} {year}")
	var got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != old {
		t.Fatalf("existing folder renamed: %q -> %q", old, got)
	}
	if err := os.Remove(filepath.Join(lf.Path, old)); err != nil {
		t.Fatal(err)
	}
	savePattern(t, svc, "{title} - {year}")
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != "Lab Show - 2025" {
		t.Fatalf("missing folder did not follow the pattern: %q", got)
	}
}

// A dropped mount or a title whose files vanished never gets re-pointed:
// the stored folder stays, so nothing is lost when the disk comes back.
func TestPatternChangeLeavesFilesAndDroppedMounts(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var old, got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&old)
	writeFile(t, filepath.Join(lf.Path, old, "Season 1", "Lab.Show.S01E01.mkv"), "x")
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Found == 0 {
		t.Fatalf("setup rescan: %v %+v", err, r)
	}
	os.RemoveAll(filepath.Join(lf.Path, old))
	savePattern(t, svc, "{title} {year}")
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != old {
		t.Fatalf("title with files re-pointed: %q -> %q", old, got)
	}
	os.RemoveAll(lf.Path)
	savePattern(t, svc, "{title} - {year}")
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != old {
		t.Fatalf("dropped mount re-pointed: %q -> %q", old, got)
	}
}

// A naming save stores the settings in its own short write and rechecks
// missing folders afterwards, outside it, so a big Library no longer runs
// past the writer's time cap (#1880).
func TestNamingSaveRepointsAfterSave(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	ns, _ := mediafiles.ReadNaming(ctx, s.Read())
	ns.ShowFolderPattern = "{title} - {year}"
	if err := library.SaveNamingAndRepoint(ctx, s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	var got string
	for i := 0; i < 200 && got != "Lab Show - 2025"; i++ {
		time.Sleep(10 * time.Millisecond)
		s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	}
	if got != "Lab Show - 2025" {
		t.Fatalf("missing folder did not follow the saved pattern: %q", got)
	}
}

// A recheck started by an older naming save changes nothing once a newer
// save is in (#1880).
func TestStaleRepointChangesNothing(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var old, got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&old)
	ns, _ := mediafiles.ReadNaming(ctx, s.Read())
	ns.ShowFolderPattern = "{title} - {year}"
	if err := library.RepointMissingFolders(ctx, s, ns, -1); err != nil {
		t.Fatal(err)
	}
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != old {
		t.Fatalf("stale recheck re-pointed: %q -> %q", old, got)
	}
}
