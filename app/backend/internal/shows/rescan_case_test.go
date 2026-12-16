package shows

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A show folder and an episode renamed only in letter case keep their
// records and episodes on a case-sensitive disk (#2057).
func TestRescanShowFollowsCaseOnlyRename(t *testing.T) {
	probe := t.TempDir()
	_ = os.WriteFile(filepath.Join(probe, "a"), nil, 0o644)
	if _, err := os.Stat(filepath.Join(probe, "A")); err == nil {
		t.Skip("case-insensitive filesystem")
	}
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	type row struct{ path, state, slots string }
	read := func() map[int64]row {
		rows, err := s.Read().Query("SELECT id, relative_path, state, slot_ids FROM files")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[int64]row{}
		for rows.Next() {
			var id int64
			var r row
			if err := rows.Scan(&id, &r.path, &r.state, &r.slots); err != nil {
				t.Fatal(err)
			}
			out[id] = r
		}
		return out
	}
	before := read()
	ep := filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.1080p.WEB-DL.H264-GRP.mkv")
	if err := os.Rename(ep, filepath.Join(filepath.Dir(ep), "lab.show.s01e01.1080p.web-dl.h264-grp.mkv")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, "Lab Show (2025)"), filepath.Join(lf.Path, "lab show (2025)")); err != nil {
		t.Fatal(err)
	}
	r, err := svc.Rescan(ctx, domain.System)
	if err != nil || r.Missing != 0 || r.Found != 0 || r.Unreachable != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	after := read()
	if len(after) != len(before) {
		t.Fatalf("%d rows, want %d", len(after), len(before))
	}
	for id, b := range before {
		a := after[id]
		if a.state != b.state || a.slots != b.slots || len(a.path) != len(b.path) || a.path[:len("lab show (2025)")] != "lab show (2025)" {
			t.Errorf("file %d: %+v, was %+v", id, a, b)
		}
	}
	var folder string
	_ = s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", res[0].TitleID).Scan(&folder)
	if folder != "lab show (2025)" {
		t.Errorf("folder_name %q", folder)
	}
}
