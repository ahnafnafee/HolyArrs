package shows

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func seasonFoldersOf(t *testing.T, s *database.Store, id int64) string {
	t.Helper()
	var v string
	if err := s.Read().QueryRow("SELECT season_folders FROM titles WHERE id = ?", id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A show's own season folder choice decides where Rename files puts its
// episodes; changing it moves nothing by itself. Off moves them up into the
// show folder and removes the season folder left empty; on puts them back,
// into a season folder already there under another spelling.
func TestRenameFollowsTheShowsSeasonFolders(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{Seasons: library.SeasonsAll}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var sid, vID int64
	if err := s.Read().QueryRow(`SELECT s.id, s.version_id FROM slots s JOIN items i ON i.id = s.item_id
		WHERE i.title_id = ? AND json_extract(i.numbers, '$.season') = 1 AND json_extract(i.numbers, '$.episode') = 1`, id).Scan(&sid, &vID); err != nil {
		t.Fatal(err)
	}
	rel, release := "Lab Show (2025)/Season 1/Lab.Show.S01E01.1080p.WEB.H264-HOLYARRS.mkv", "Lab.Show.S01E01.1080p.WEB.H264-HOLYARRS"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
	f := mediafiles.File{SlotIDs: []int64{sid}, VersionID: vID, RelativePath: rel, Size: 10, AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{"step": "1080p_web"}, ReleaseName: &release, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	rename := func(want string) {
		t.Helper()
		plan, err := library.PlanRename(ctx, s.Read(), []int64{id})
		if err != nil || len(plan) != 1 || plan[0].To != want || plan[0].Skip != "" {
			t.Fatalf("plan %+v %v, want %s", plan, err, want)
		}
		if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
			t.Fatalf("renamed %d %v", n, err)
		}
		if got := fileRow(t, s, f.ID).RelativePath; got != want {
			t.Fatalf("db %q, want %q", got, want)
		}
	}
	bad := "sideways"
	if _, err := svc.Edit(ctx, id, library.TitleChange{SeasonFolders: &bad}, false, domain.System); !errors.Is(err, library.ErrBadSeasonFolders) {
		t.Fatalf("bad choice: %v", err)
	}
	off := mediafiles.SeasonFoldersOff
	if _, err := svc.Edit(ctx, id, library.TitleChange{SeasonFolders: &off}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if seasonFoldersOf(t, s, id) != off {
		t.Fatal("the choice was not saved")
	}
	if _, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("the edit moved the file: %v", err)
	}
	flat := "Lab Show (2025)/Lab Show - S01E01 - Pilot 1080p WEB.mkv"
	rename(flat)
	if _, err := os.Stat(filepath.Join(lf.Path, "Lab Show (2025)", "Season 1")); !os.IsNotExist(err) {
		t.Fatalf("the emptied season folder stays: %v", err)
	}
	// On, with a season folder already there under another spelling that
	// holds something else: the episode joins it and nothing is removed.
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 01", "season01-poster.jpg"), "art")
	on := mediafiles.SeasonFoldersOn
	if _, err := svc.Edit(ctx, id, library.TitleChange{SeasonFolders: &on}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	rename("Lab Show (2025)/Season 01/Lab Show - S01E01 - Pilot 1080p WEB.mkv")
	if _, err := os.Stat(filepath.Join(lf.Path, "Lab Show (2025)", "Season 01", "season01-poster.jpg")); err != nil {
		t.Fatal(err)
	}
}

// An adopted show folder keeps the layout found on disk: season folders
// read as on, episodes straight in the show folder as off. A choice brought
// from the old app wins over the disk.
func TestAdoptReadsTheSeasonFolderLayout(t *testing.T) {
	for _, tc := range []struct {
		name, from, want string
		flat             bool
	}{
		{"season folders", "", mediafiles.SeasonFoldersOn, false},
		{"flat", "", mediafiles.SeasonFoldersOff, true},
		{"old app", mediafiles.SeasonFoldersOff, mediafiles.SeasonFoldersOff, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			if tc.flat {
				writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Lab.Show.S01E01.1080p.WEB-DL.H264-GRP.mkv"), "a")
				writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Lab.Show.S02E01.720p.HDTV.x264-GRP.mkv"), "c")
			} else {
				showTree(t, lf.Path)
			}
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100", SeasonFolders: tc.from}}, domain.System)
			if err != nil || len(res) != 1 || res[0].Error != "" {
				t.Fatalf("%+v %v", res, err)
			}
			if got := seasonFoldersOf(t, s, res[0].TitleID); got != tc.want {
				t.Fatalf("season folders %q, want %q", got, tc.want)
			}
		})
	}
}
