package shows

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A double file adopted before "1x01-02" was read as two episodes (#1605)
// stays on its first episode through rescans; the one-time repair adds the
// second, and leaves alone an episode that is downloading or has its own file.
func TestRelinkMultiEpisode(t *testing.T) {
	for _, then := range []string{"empty", "downloading", "own file", "removed", "renamed"} {
		svc, s, _, _ := addShowService(t)
		ctx := context.Background()
		lf := addShowFolder(t, s)
		writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab Show - 1x01-02 - WEBRip-2160p x265.mkv"), strings.Repeat("a", 300))
		res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
		if err != nil || res[0].Error != "" {
			t.Fatalf("adopt: %+v %v", res, err)
		}
		id := res[0].TitleID
		eps := episodes(t, s, id)
		first, second := eps["S01E01"].SlotID, eps["S01E02"].SlotID
		var fid int64
		if err := s.Read().QueryRow("SELECT file_id FROM slots WHERE id = ?", first).Scan(&fid); err != nil {
			t.Fatal(err)
		}
		// What the old reader left behind.
		if err := s.Write(ctx, execTx("UPDATE files SET slot_ids = json_array(?) WHERE id = ?", first, fid)); err != nil {
			t.Fatal(err)
		}
		if err := s.Write(ctx, execTx("UPDATE slots SET file_id = NULL, state = 'wanted', good_enough = 0 WHERE id = ?", second)); err != nil {
			t.Fatal(err)
		}
		if then == "downloading" {
			if err := s.Write(ctx, execTx("UPDATE slots SET state = 'downloading' WHERE id = ?", second)); err != nil {
				t.Fatal(err)
			}
		}
		if then == "removed" {
			// The owner removed that episode on purpose.
			if err := s.Write(ctx, execTx("UPDATE slots SET state = 'removed' WHERE id = ?", second)); err != nil {
				t.Fatal(err)
			}
		}
		if then == "renamed" {
			// Renamed to the first episode alone since; the release name keeps both.
			dir := filepath.Join(lf.Path, "Lab Show (2025)", "Season 1")
			if err := os.Rename(filepath.Join(dir, "Lab Show - 1x01-02 - WEBRip-2160p x265.mkv"), filepath.Join(dir, "Lab Show - S01E01.mkv")); err != nil {
				t.Fatal(err)
			}
			if err := s.Write(ctx, execTx("UPDATE files SET relative_path = replace(relative_path, 'Lab Show - 1x01-02 - WEBRip-2160p x265.mkv', 'Lab Show - S01E01.mkv'), release_name = 'Lab Show - 1x01-02 - WEBRip-2160p x265' WHERE id = ?", fid)); err != nil {
				t.Fatal(err)
			}
		}
		if then == "own file" {
			// The second episode got a copy of its own since.
			writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab Show - S01E02.mkv"), "b")
		}
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}

		n, err := svc.RelinkMultiEpisode(ctx)
		if err != nil {
			t.Fatal(err)
		}
		slots := fileRow(t, s, fid).SlotIDs
		ep := episodes(t, s, id)["S01E02"]
		if then != "empty" && then != "renamed" {
			var other int64
			if err := s.Read().QueryRow("SELECT coalesce(file_id, 0) FROM slots WHERE id = ?", second).Scan(&other); err != nil {
				t.Fatal(err)
			}
			if n != 0 || !slices.Equal(slots, []int64{first}) || other == fid ||
				then == "downloading" && ep.State != mediafiles.SlotDownloading || then == "own file" && other == 0 {
				t.Fatalf("%s: n %d slots %v state %s file %d", then, n, slots, ep.State, other)
			}
			continue
		}
		if n != 1 || !slices.Equal(slots, []int64{first, second}) || ep.State != episodes(t, s, id)["S01E01"].State {
			t.Fatalf("%s: n %d slots %v state %s", then, n, slots, ep.State)
		}
		if n, err := svc.RelinkMultiEpisode(ctx); err != nil || n != 0 {
			t.Fatalf("second run: %d %v", n, err)
		}
	}
}

// A double imported for one episode alone, before the import filled both, gets
// its other one too, also on an install where the adopted files were done. A
// number of an episode's name lists no episode.
func TestRelinkImportedDouble(t *testing.T) {
	for what, c := range map[string]struct {
		release, disk string
		want          int
	}{
		"double":                       {"Lab.Show.S01E01E02.1080p.WEB.H264-HOLYARRS", "Lab Show - S01E01-E02", 1},
		"running numbers":              {"[Grp] Lab Show - 01-02 [1080p]", "Lab Show - S01E01-E02", 1},
		"number of the episode's name": {"Lab.Show.S01E01-2.Days.1080p.WEB.H264-GRP", "Lab Show - S01E01-E02", 0},
		"release held a single":        {"Lab.Show.S01E01E02.1080p.WEB.H264-HOLYARRS", "Lab Show - S01E01", 0},
		"single":                       {"Lab.Show.S01E01.1080p.WEB.H264-HOLYARRS", "Lab Show - S01E01", 0},
	} {
		release, want := c.release, c.want
		t.Run(what, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab Show - S01E01.mkv"), strings.Repeat("a", 300))
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt: %+v %v", res, err)
			}
			id := res[0].TitleID
			first, second := episodes(t, s, id)["S01E01"].SlotID, episodes(t, s, id)["S01E02"].SlotID
			var fid int64
			if err := s.Read().QueryRow("SELECT file_id FROM slots WHERE id = ?", first).Scan(&fid); err != nil {
				t.Fatal(err)
			}
			if n, err := svc.RelinkMultiEpisode(ctx); err != nil || n != 0 {
				t.Fatalf("before: %d %v", n, err)
			}
			// What an install that already ran it once, for adopted files, has.
			if err := s.Write(ctx, execTx("DELETE FROM settings WHERE key = ?", importedRelinkedSetting)); err != nil {
				t.Fatal(err)
			}
			if err := s.Write(ctx, execTx("UPDATE files SET origin = 'imported', release_name = ?, relative_path = replace(relative_path, 'Lab Show - S01E01', ?) WHERE id = ?", release, c.disk, fid)); err != nil {
				t.Fatal(err)
			}
			n, err := svc.RelinkMultiEpisode(ctx)
			if err != nil || n != want {
				t.Fatalf("n %d %v, want %d", n, err, want)
			}
			slots := []int64{first}
			if want == 1 {
				slots = append(slots, second)
			}
			if got := fileRow(t, s, fid).SlotIDs; !slices.Equal(got, slots) {
				t.Errorf("the file fills %v, want %v", got, slots)
			}
			if a, b := episodes(t, s, id)["S01E01"].State, episodes(t, s, id)["S01E02"].State; (a == b) != (want == 1) {
				t.Errorf("S01E01 is %s and S01E02 %s", a, b)
			}
			if n, err := svc.RelinkMultiEpisode(ctx); err != nil || n != 0 {
				t.Errorf("second run: %d %v", n, err)
			}
		})
	}
}

// The reported name (#1605) gives both episodes, checked by their names.
func TestMapReportedDoubleFile(t *testing.T) {
	sh := metadata.Show{Source: "tmdb", Name: "The Expanse", Year: 2015, Episodes: []metadata.Episode{
		{Season: 1, Number: 9, Name: "Critical Mass"}, {Season: 1, Number: 10, Name: "Leviathan Wakes"}}}
	f := mapEpisodeFiles([]library.AdoptVideo{{Path: "Stagione 1/The Expanse - 1x09-10 - Critical Mass + Leviathan Wakes - WEBRip-2160p x265.mkv", Size: 1 << 30}}, sh, "aired")[0]
	if !slices.Equal(f.Keys, [][2]int{{1, 9}, {1, 10}}) {
		t.Fatalf("%v %s", f.Keys, f.Why)
	}
}
