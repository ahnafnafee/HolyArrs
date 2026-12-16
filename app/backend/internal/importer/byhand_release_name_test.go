package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const grabbedDune = "Dune.Part.Two.2024.UHD.BluRay.2160p.DDP.7.1.x265-GRP"

func recordedRelease(t *testing.T, s *database.Store, slotID int64) mediafiles.File {
	t.Helper()
	var sl mediafiles.Slot
	var f mediafiles.File
	ctx := context.Background()
	if database.Get(ctx, s.Read(), "slots", slotID, &sl) != nil || sl.FileID == nil || database.Get(ctx, s.Read(), "files", *sl.FileID, &f) != nil || f.ReleaseName == nil {
		t.Fatalf("no file recorded for slot %d: %+v", slotID, sl)
	}
	return f
}

func execAll(t *testing.T, s *database.Store, qs ...[]any) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, q := range qs {
			if _, err := tx.Exec(q[0].(string), q[1:]...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// #1841: a loosely named movie file imported by hand from a grabbed
// download keeps the grabbed release's name, as the automatic import does,
// so Pick Rules judge it and the file is named by it.
func TestByHandImportKeepsGrabbedReleaseName(t *testing.T) {
	for _, tc := range []struct {
		name    string
		files   []string
		release bool
		review  bool   // Review's import; else Import files by hand on the download's folder
		other   bool   // the download was grabbed for another movie
		want    string // the recorded release name
		step    string // the quality step recorded, from the release where the file gives none
	}{
		{name: "review", files: []string{"Dune Part Two.mkv"}, release: true, review: true, want: grabbedDune, step: "2160p_bluray"},
		{name: "by hand on the download", files: []string{"Dune Part Two.mkv"}, release: true, want: grabbedDune, step: "2160p_bluray"},
		{name: "no release", files: []string{"Dune Part Two.mkv"}, review: true, want: "Dune Part Two"},
		{name: "two videos keep the file's name", files: []string{"Dune Part Two.mkv", "Dune Part Two Extended.mkv"}, release: true, want: "Dune Part Two", step: "2160p_bluray"},
		{name: "another movie's download", files: []string{"Dune Part Two.mkv"}, release: true, other: true, want: "Dune Part Two"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := setup(t)
			ctx := context.Background()
			seen := make([]string, len(tc.files))
			for i, f := range tc.files {
				seen[i] = grabbedDune + "/" + f
			}
			setFilesSeen(t, w, seen...)
			if tc.release {
				sentByHolyArrs(t, w)
				execAll(t, w.s, []any{"UPDATE releases SET name = ?", grabbedDune})
			}
			execAll(t, w.s, []any{"UPDATE slots SET state = ? WHERE id = ?", mediafiles.SlotNeedsADecision, w.slotID})
			if tc.other {
				execAll(t, w.s, []any{"UPDATE downloads SET slot_ids = '[9999]' WHERE id = ?", w.dlID})
			}
			im := &Importer{Store: w.s}
			var r ByHandResult
			var err error
			if tc.review {
				r, err = im.ImportReviewFile(ctx, w.slotID, w.dlID, false, domain.System)
			} else {
				var rs []ByHandResult
				rs, err = im.ImportByHand(ctx, []ByHandItem{{Path: filepath.Join(w.dl, grabbedDune, tc.files[0]), SlotID: w.slotID}}, domain.System)
				if len(rs) == 1 {
					r = rs[0]
				}
			}
			if err != nil || r.Outcome != "placed" {
				t.Fatalf("import %+v %v", r, err)
			}
			f := recordedRelease(t, w.s, w.slotID)
			if *f.ReleaseName != tc.want {
				t.Fatalf("release name %q, want %q (placed %s)", *f.ReleaseName, tc.want, r.Target)
			}
			if st, _ := f.MediaInfo["step"].(string); tc.step != "" && st != tc.step {
				t.Fatalf("step %q, want %q", st, tc.step)
			}
		})
	}
}

// The same holds for an episode: one video from a one-episode grab keeps
// the release's name.
func TestByHandEpisodeKeepsGrabbedReleaseName(t *testing.T) {
	const rel = "Copper.Valley.S01E01.1080p.WEB.H264-GRP"
	w := showSetup(t, []int{1}, "Copper Valley 1.mkv")
	ctx := context.Background()
	execAll(t, w.s,
		[]any{"UPDATE releases SET name = ? WHERE id = ?", rel, w.relID},
		[]any{"UPDATE slots SET state = ? WHERE id = ?", mediafiles.SlotNeedsADecision, w.slots[1]})
	im := &Importer{Store: w.s}
	rs, err := im.ImportByHand(ctx, []ByHandItem{{Path: filepath.Join(w.dl, packName, "Copper Valley 1.mkv"), SlotID: w.slots[1]}}, domain.System)
	if err != nil || len(rs) != 1 || rs[0].Outcome != "placed" {
		t.Fatalf("import %+v %v", rs, err)
	}
	if f := recordedRelease(t, w.s, w.slots[1]); *f.ReleaseName != rel {
		t.Fatalf("release name %q, want %q", *f.ReleaseName, rel)
	}
}
