package library

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An artist matched to the wrong MusicBrainz artist is removed with its
// files kept and the right one added: the scan after the add takes the files
// in its folder, with no rescan by hand and before anything is searched.
func TestAddedArtistTakesFilesOfRemovedArtist(t *testing.T) {
	svc, s, fm, lf := musicService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	labMusicFolder(t, lf.Path)
	const right = "90000000-0000-0000-0000-000000000001"
	a := fm.artists[labArtist]
	a.MBID = right
	fm.artists[right] = a
	adopt := func(mbid string) AdoptResult {
		t.Helper()
		res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + mbid}}, domain.System)
		if err != nil || res[0].Error != "" {
			t.Fatalf("%+v %v", res, err)
		}
		return res[0]
	}
	remove := func(id int64) {
		t.Helper()
		if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	linked := func(id int64) (n int) {
		t.Helper()
		if err := s.Read().QueryRow(`SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id
			WHERE i.title_id = ? AND s.file_id IS NOT NULL AND s.state IN ('in_library', 'better_wanted')`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first := adopt(labArtist)
	remove(first.TitleID)

	id, _, err := svc.AddArtist(ctx, right, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "by_hand"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	job := jobs.Job{Kind: KindScanTitle, Subject: &domain.Subject{Type: "title", ID: id}, Params: map[string]any{"then": []any{stepSearchWanted}}}
	if err := svc.handleScan(ctx, &jobs.Run{Job: job}); err != nil {
		t.Fatal(err)
	}
	// The deluxe bonus disc waits: a rescan switches Pressing only by tags.
	if n := linked(id); n != first.Episodes-1 {
		t.Fatalf("tracks with a file %d, want %d", n, first.Episodes-1)
	}
	var searches int
	if err := s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = ?", jobs.KindSearchMissing).Scan(&searches); err != nil || searches != 1 {
		t.Fatalf("searches queued %d %v", searches, err)
	}

	// Changing one's mind goes both ways, and the removed artist holds nothing.
	remove(id)
	if back := adopt(labArtist); back.TitleID != first.TitleID || linked(back.TitleID) != first.Episodes || linked(id) != 0 {
		t.Fatalf("back to the first: %+v, linked %d and %d", back, linked(back.TitleID), linked(id))
	}
}

// Two artists kept in one folder never take each other's files.
func TestAddedArtistLeavesFilesOfArtistStillInLibrary(t *testing.T) {
	svc, s, fm, lf := musicService(t)
	ctx := context.Background()
	labMusicFolder(t, lf.Path)
	const other = "90000000-0000-0000-0000-000000000002"
	a := fm.artists[labArtist]
	a.MBID = other
	fm.artists[other] = a
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.AddArtist(ctx, other, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "by_hand"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.handleScan(ctx, &jobs.Run{Job: jobs.Job{Kind: KindScanTitle, Subject: &domain.Subject{Type: "title", ID: id}}}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE version_id IN (SELECT id FROM versions WHERE title_id = ?)", id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("took %d files %v", n, err)
	}
}

// A removed artist imported again from another folder does not come back
// holding the files another artist took meanwhile: each file has one owner.
func TestRemovedArtistComesBackWithoutTakenFiles(t *testing.T) {
	svc, s, fm, lf := musicService(t)
	ctx := context.Background()
	labMusicFolder(t, lf.Path)
	writeFile(t, filepath.Join(lf.Path, "Lab Band (Mali)", "Old Days (2010)", "01 - Song 1.mp3"), "another")
	const right = "90000000-0000-0000-0000-000000000001"
	a := fm.artists[labArtist]
	a.MBID = right
	fm.artists[right] = a
	adopt := func(folder, mbid string) int64 {
		t.Helper()
		res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: folder, ID: "mbid:" + mbid}}, domain.System)
		if err != nil || res[0].Error != "" {
			t.Fatalf("%+v %v", res, err)
		}
		return res[0].TitleID
	}
	first := adopt("Lab Band", labArtist)
	if _, err := svc.Remove(ctx, first, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	adopt("Lab Band", right)
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if id := adopt("Lab Band (Mali)", labArtist); id != first {
		t.Fatalf("came back as %d, was %d", id, first)
	}
	var shared, held int
	if err := s.Read().QueryRow(`SELECT count(*) FROM (SELECT 1 FROM files WHERE state = 'present' GROUP BY relative_path HAVING count(*) > 1)`).Scan(&shared); err != nil {
		t.Fatal(err)
	}
	if err := s.Read().QueryRow(`SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? AND s.file_id IS NOT NULL`, first).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if shared != 0 || held != 1 {
		t.Fatalf("%d files with two owners, %d tracks held, want 0 and 1", shared, held)
	}
}
