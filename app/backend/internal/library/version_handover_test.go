package library

import (
	"context"
	"database/sql"
	"errors"
	"path"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestHandover(t *testing.T) {
	main, held, stuck := mediafiles.VersionHold{ID: 1, Main: true}, mediafiles.VersionHold{ID: 1, Main: true, Filled: true}, mediafiles.VersionHold{ID: 1, Main: true, Stuck: true}
	for name, c := range map[string]struct {
		holds []mediafiles.VersionHold
		want  int64
	}{
		"no Versions":                        {nil, 0},
		"the only Version stays":             {[]mediafiles.VersionHold{main}, 0},
		"main with a file stays":             {[]mediafiles.VersionHold{held, {ID: 2, Filled: true}}, 0},
		"an old copy not put back stays":     {[]mediafiles.VersionHold{stuck, {ID: 2, Filled: true}}, 0},
		"the one with a file":                {[]mediafiles.VersionHold{main, {ID: 2}, {ID: 3, Filled: true}, {ID: 4, Filled: true}}, 3},
		"the oldest while none has a file":   {[]mediafiles.VersionHold{main, {ID: 2}, {ID: 3}}, 2},
		"main is not the oldest":             {[]mediafiles.VersionHold{{ID: 1, Filled: true}, {ID: 2, Main: true}}, 1},
		"main with a file, not the oldest":   {[]mediafiles.VersionHold{{ID: 1, Filled: true}, {ID: 2, Main: true, Filled: true}}, 0},
		"an unmatched video never picks":     {[]mediafiles.VersionHold{main, {ID: 2, Notes: []mediafiles.VersionNote{{Path: "a.mkv", Reason: "movie_more_than_one"}}}, {ID: 3, Filled: true}}, 3},
		"another Version's stuck copy is ok": {[]mediafiles.VersionHold{main, {ID: 2, Stuck: true}}, 2},
	} {
		if got := handover(c.holds); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// Main and a second Version keep their files in one movie folder. HolyArrs
// deletes Main's file: a restore puts it back where it was, and after a
// second delete Main can go, the other Version taking over with its file and
// its own settings.
func TestRemoveMainWhoseFileWasDeleted(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	main := versionsOf(t, s, id)[0]
	first := putFile(t, s, lf, id, path.Join(main.FolderName, "Dune 1080p.mkv"), "Dune.1080p-X", "imported")
	other, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", LibraryFolderID: lf.ID, SharedWith: main.ID, Edition: "Final Cut"}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	rel := path.Join(main.FolderName, "Dune 2160p.mkv")
	writeFile(t, lf.Path+"/"+rel, "video")
	second := mediafiles.File{SlotIDs: []int64{}, VersionID: other.ID, RelativePath: rel, Size: 10, AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
	for _, sl := range slotsOf(t, s, id) {
		if sl.VersionID == other.ID {
			second.SlotIDs = append(second.SlotIDs, sl.ID)
		}
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if second.ID, err = database.Insert(tx, "files", &second, domain.System); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE version_id = ?", second.ID, other.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	next := func() int64 {
		t.Helper()
		n, err := MainHandover(ctx, s.Read(), id)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	stop := func() {
		t.Helper()
		if p, err := svc.StopVersion(ctx, id, main.ID, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil || len(p.Held) != 1 {
			t.Fatalf("%+v %v", p, err)
		}
	}
	stop()
	res, _, err := svc.RestoreHeld(ctx, []int64{first.ID}, "", domain.System)
	if err != nil || len(res) != 1 || res[0].Result != "restored" || res[0].Path != first.RelativePath || !onDisk(lf, first.RelativePath) {
		t.Fatalf("back in the shared folder: %+v %v", res, err)
	}
	if err := RemoveVersionAsked(ctx, s, id, main.ID, true, domain.System); !errors.Is(err, ErrVersionHasFiles) || next() != 0 {
		t.Fatalf("main with a file stays: %v", err)
	}
	stop()
	// A trailer a scan noted in the folder holds nothing; a video nobody
	// matched does, and the answer says so.
	extra := "extra"
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: main.ID, RelativePath: path.Join(main.FolderName, "making of.mkv"), Size: 1,
			AddedAt: now, Languages: []string{}, MediaInfo: map[string]any{}, Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &extra}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	note := func(reason string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET leftover_reason = ? WHERE version_id = ? AND origin = 'found'", reason, main.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	note("movie_more_than_one")
	if err := RemoveVersionAsked(ctx, s, id, main.ID, true, domain.System); !errors.Is(err, ErrVersionHasFiles) || next() != 0 {
		t.Fatalf("an unmatched video keeps main: %v", err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET leftover_dismissed = 1 WHERE version_id = ? AND origin = 'found'", main.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if next() != 0 {
		t.Fatal("a video a person set aside keeps main: a scan would take it for the other Version's file")
	}
	note("extra")
	if next() != other.ID {
		t.Fatalf("handover %d, want %d", next(), other.ID)
	}
	var held *HeldFilesError
	if err := RemoveVersionAsked(ctx, s, id, main.ID, false, domain.System); !errors.As(err, &held) || held.N != 1 {
		t.Fatalf("a file in Recently deleted is asked about: %v", err)
	}
	if err := RemoveVersion(ctx, s, id, main.ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("only a person removes main: %v", err)
	}
	if err := RemoveVersionAsked(ctx, s, id, main.ID, true, domain.System); err != nil {
		t.Fatal(err)
	}
	got := versionsOf(t, s, id)
	if len(got) != 1 || got[0].ID != other.ID || !got[0].IsMain || got[0].Label != "4K" || got[0].Edition != "Final Cut" || got[0].FolderName != other.FolderName {
		t.Fatalf("versions %+v", got)
	}
	if got[0].SharedFolder {
		t.Fatal("alone in its folder now, scans must look there again")
	}
	if f := fileRow(t, s, second.ID); f.State != "present" || f.RelativePath != rel || !onDisk(lf, rel) {
		t.Fatalf("the other file %+v", f)
	}
	for _, sl := range slotsOf(t, s, id) {
		if sl.VersionID != other.ID || sl.State != "in_library" {
			t.Fatalf("slots %+v", sl)
		}
	}
}

// Main's file is only out of reach: its share is not mounted, and the local
// folder under it holds something else. Main and its record stay.
func TestRemoveMainWhoseDriveIsAway(t *testing.T) {
	_, s, lf, id := renameWorld(t)
	ctx := context.Background()
	main := versionsOf(t, s, id)[0]
	f := putFile(t, s, lf, id, path.Join(main.FolderName, "Dune 1080p.mkv"), "Dune.1080p-X", "imported")
	if _, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", LibraryFolderID: lf.ID}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'missing' WHERE id = ?", f.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	dropDrive(t, lf.Path)
	writeFile(t, lf.Path+"/local.txt", "x")
	if err := RemoveVersionByHand(ctx, s, id, main.ID, domain.System); !errors.Is(err, ErrFolderUnread) {
		t.Fatalf("drive away: %v", err)
	}
	if got := versionsOf(t, s, id); len(got) != 2 || !got[0].IsMain || fileRow(t, s, f.ID).State != "missing" {
		t.Fatalf("versions %+v", got)
	}
}

// The mark of a shared folder stays on the last Version while the folder also
// holds another movie's file or a video nobody matched.
func TestRemoveVersionKeepsTheSharedMark(t *testing.T) {
	for _, c := range []string{"alone", "another movie in a subfolder", "an unmatched video"} {
		t.Run(c, func(t *testing.T) {
			_, s, lf, id := renameWorld(t)
			ctx := context.Background()
			main := versionsOf(t, s, id)[0]
			cut, err := AddVersion(ctx, s, id, VersionInput{Label: "Cut", LibraryFolderID: lf.ID, SharedWith: main.ID}, nil, now, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			switch c {
			case "another movie in a subfolder":
				other, err := AddMovie(ctx, s, metadata.Movie{Name: "Arrival", Year: 2016, IDs: map[string]string{"tmdb": "329865"}}, AddOptions{}, nil, now, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				putFile(t, s, lf, other, path.Join(main.FolderName, "Arrival", "a.mkv"), "A-X", "imported")
			case "an unmatched video":
				f := putFile(t, s, lf, id, path.Join(main.FolderName, "b.mkv"), "B-X", "found")
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE files SET slot_ids = '[]', leftover_reason = 'movie_more_than_one' WHERE id = ?", f.ID)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := RemoveVersionByHand(ctx, s, id, cut.ID, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := versionsOf(t, s, id); len(got) != 1 || got[0].SharedFolder != (c != "alone") {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestExtraNote(t *testing.T) {
	for _, c := range []struct {
		n    mediafiles.VersionNote
		want bool
	}{
		{mediafiles.VersionNote{Path: "Heat (1995)/Heat-trailer.mkv", Reason: "extra"}, true},
		{mediafiles.VersionNote{Path: "Heat (1995)/Heat-trailer.mkv"}, true},
		{mediafiles.VersionNote{Path: "Heat (1995)/Heat 4K.mkv"}, false},
		{mediafiles.VersionNote{Path: "Heat (1995)/Heat 4K.mkv", Reason: "movie_more_than_one"}, false},
		{mediafiles.VersionNote{Path: "Heat (1995)/Featurettes/Making of.mkv", Reason: "no_episode_numbers"}, true},
		{mediafiles.VersionNote{Path: "Heat (1995)/Season 01/Pilot.mkv", Reason: "no_episode_numbers"}, false},
		{mediafiles.VersionNote{Path: "Heat (1995)/Specials/Christmas.mkv", Reason: "no_episode_numbers"}, false},
		{mediafiles.VersionNote{Path: "Heat (1995)/Featurettes/S01E09.mkv", Reason: "episode_not_listed"}, false},
	} {
		if got := extraNote("Heat (1995)", c.n); got != c.want {
			t.Errorf("%+v: %v", c.n, got)
		}
	}
}

// Main and an empty second Version share a movie folder, scanned before and
// after Main goes. A trailer there is never taken for the Version left; a cut
// a person set aside keeps Main, so it can't become the other one's file.
func TestRemoveMainThenRescan(t *testing.T) {
	for _, cut := range []bool{false, true} {
		t.Run(map[bool]string{false: "a trailer", true: "a cut set aside"}[cut], func(t *testing.T) {
			svc, s, lf, id := renameWorld(t)
			ctx := context.Background()
			main := versionsOf(t, s, id)[0]
			own := putFile(t, s, lf, id, path.Join(main.FolderName, "Dune 1080p.mkv"), "Dune.1080p-X", "imported")
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE version_id = ?", own.ID, main.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			other, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", LibraryFolderID: lf.ID, SharedWith: main.ID}, nil, now, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			beside := path.Join(main.FolderName, "Dune 1080p-trailer.mkv")
			if cut {
				beside = path.Join(main.FolderName, "Dune fan edit.mkv")
			}
			writeFile(t, lf.Path+"/"+beside, "video")
			if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
				t.Fatal(err)
			}
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE files SET leftover_dismissed = ? WHERE version_id = ? AND origin = 'found'", cut, main.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if p, err := svc.StopVersion(ctx, id, main.ID, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil || len(p.Held) != 1 || !onDisk(lf, beside) {
				t.Fatalf("only Main's own file goes: %+v %v", p, err)
			}
			err = RemoveVersionAsked(ctx, s, id, main.ID, true, domain.System)
			if cut {
				if !errors.Is(err, ErrVersionHasFiles) || len(versionsOf(t, s, id)) != 2 {
					t.Fatalf("a cut set aside: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
				t.Fatal(err)
			}
			fs, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "version_id = ? AND state = 'present'", other.ID)
			if err != nil || len(fs) != 1 || fs[0].RelativePath != beside || fs[0].Origin != "found" || !onDisk(lf, beside) {
				t.Fatalf("the scan sees the trailer again, and only notes it: %+v %v", fs, err)
			}
			for _, sl := range slotsOf(t, s, id) {
				if sl.FileID != nil {
					t.Fatalf("taken for the 4K copy: %+v", sl)
				}
			}
		})
	}
}
