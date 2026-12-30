package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// artistWithUnknown is the lab artist with n unknown tracks in a new folder,
// the first the biggest, so they are recorded in name order.
func artistWithUnknown(t *testing.T, n int) (*Service, *database.Store, mediafiles.LibraryFolder) {
	t.Helper()
	svc, s, _, lf := musicService(t)
	labMusicFolder(t, lf.Path)
	if res, err := svc.Adopt(context.Background(), lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System); err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		writeFile(t, filepath.Join(lf.Path, "Lab Band", "Box", fmt.Sprintf("take %03d.mp3", i)), strings.Repeat("x", n-i))
	}
	return svc, s, lf
}

func boxTracks(t *testing.T, s *database.Store) string {
	return raceString(t, s, "SELECT count(*) FROM files WHERE relative_path LIKE 'Lab Band/Box/%' AND origin = 'found'")
}

// Every unknown track is recorded once, on both sides of a full batch.
func TestRescanRecordsFoundTracksInBatches(t *testing.T) {
	for _, n := range []int{1, rescanBatch, rescanBatch + 1, rescanBatch*2 + 50} {
		svc, s, _ := artistWithUnknown(t, n)
		for pass, want := range []int{n, 0} {
			if r, err := svc.Rescan(context.Background(), domain.System); err != nil || r.Found != want {
				t.Fatalf("%d tracks, pass %d: %+v %v", n, pass, r, err)
			}
		}
		if got := boxTracks(t, s); got != fmt.Sprint(n) {
			t.Fatalf("%d tracks: %s recorded", n, got)
		}
	}
}

// A track that can't be saved leaves the ones before it saved.
func TestRescanKeepsFoundTracksBeforeABadOne(t *testing.T) {
	svc, s, _ := artistWithUnknown(t, rescanBatch*2)
	raceExec(t, s, `CREATE TRIGGER bad_track BEFORE INSERT ON files WHEN NEW.relative_path LIKE '%take 150.mp3' BEGIN SELECT RAISE(ABORT, 'bad track'); END`)
	if _, err := svc.Rescan(context.Background(), domain.System); err == nil || !strings.Contains(err.Error(), "bad track") {
		t.Fatalf("rescan: %v", err)
	}
	if got := boxTracks(t, s); got != "150" {
		t.Fatalf("%s recorded, want the 150 before the bad one", got)
	}
	raceExec(t, s, "DROP TRIGGER bad_track")
	if r, err := svc.Rescan(context.Background(), domain.System); err != nil || r.Found != 50 {
		t.Fatalf("next rescan: %+v %v", r, err)
	}
}

// Two files whose names differ only in capitals count as one, as before
// batches: only the first is recorded.
func TestRescanRecordsNamesDifferingInCapitalsOnce(t *testing.T) {
	svc, s, lf := artistWithUnknown(t, 0)
	dir := filepath.Join(lf.Path, "Lab Band", "Box")
	writeFile(t, filepath.Join(dir, "Demo.mp3"), "bigger")
	writeFile(t, filepath.Join(dir, "demo.mp3"), "small")
	if ents, err := os.ReadDir(dir); err != nil || len(ents) != 2 {
		t.Skip("this disk ignores capitals")
	}
	if r, err := svc.Rescan(context.Background(), domain.System); err != nil || r.Found != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if got := raceString(t, s, "SELECT group_concat(relative_path) FROM files WHERE relative_path LIKE 'Lab Band/Box/%'"); got != "Lab Band/Box/Demo.mp3" {
		t.Fatalf("recorded %q", got)
	}
}
