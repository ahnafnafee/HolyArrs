package importer

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An import of a Usenet season pack or album is cut off after its files moved,
// and its tries run out. One file is written down where it lies, by a person or
// by a scan. The next try finishes the others and leaves that one in the
// Library: in the download folder it would go with the finished job.
func TestRetryLeavesWhatTheLibraryRecordedSince(t *testing.T) {
	ctx := context.Background()
	for how, record := range map[string]func(*testing.T, cutWorld, *Importer, mediafiles.PlanStep){
		"by hand": func(t *testing.T, w cutWorld, im *Importer, st mediafiles.PlanStep) {
			res, err := im.ImportByHand(ctx, []ByHandItem{{Path: st.TargetPath, SlotID: st.TargetSlotIDs[0]}}, domain.System)
			if err != nil || len(res) != 1 || res[0].Outcome != "placed" {
				t.Fatalf("by hand %+v %v", res, err)
			}
		},
		"by a scan": func(t *testing.T, w cutWorld, _ *Importer, st mediafiles.PlanStep) {
			id := recordFile(t, w.s, w.lib, st, "adopted", time.Now())
			if err := execSQL(w.s, "UPDATE slots SET file_id = ?, state = 'in_library', active_download_id = NULL WHERE id = ?", id, st.TargetSlotIDs[0]); err != nil {
				t.Fatal(err)
			}
		},
	} {
		for _, w := range cutWorlds(t)[1:] {
			t.Run(w.name+" "+how, func(t *testing.T) {
				usenet(t, w.s)
				im := &Importer{Store: w.s, MayMove: mayMove}
				crashAt = func(stage string) error {
					if stage == "placed" {
						return errors.New("killed")
					}
					return nil
				}
				imp, err := im.Import(ctx, w.dlID, false, domain.System)
				crashAt = nil
				if err == nil {
					t.Fatal("no crash")
				}
				im.backToCard(ctx, w.dlID, gaveUpWhy)
				one, two := imp.Plan[0], imp.Plan[1]
				if !exists(one.TargetPath) || exists(one.SourceFile) {
					t.Fatal("the first try moved nothing")
				}
				record(t, w, im, one)

				if im.wakeGaveUp(ctx, w.dlID) == 0 {
					t.Fatal("nothing left to try")
				}
				if imp, err = im.Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "done" {
					t.Fatalf("next try %+v %v", imp, err)
				}
				if !exists(one.TargetPath) {
					t.Error("a file the Library lists was taken out of its folder")
				}
				if n := presentAt(t, w.s, w.lib, two.TargetPath); n != 1 || !exists(two.TargetPath) {
					t.Errorf("the other file: %d records, there %v", n, exists(two.TargetPath))
				}
			})
		}
	}
}

// Only a File added after the cut-off import began keeps a moved file in the
// Library. The copy it replaces under the same name, a scan's bare note and a
// File of another Library folder do not: the moved file would stay unrecorded.
func TestRestoreAsksWhatWasRecordedSince(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		origin string
		added  time.Duration // since it began
		folder int64         // beside its own
		stays  bool
	}{
		"nothing recorded":          {},
		"imported since":            {origin: "imported", added: time.Minute, stays: true},
		"adopted since":             {origin: "adopted", added: time.Minute, stays: true},
		"the old copy, same name":   {origin: "imported", added: -time.Hour},
		"a note of a scan":          {origin: "found", added: time.Minute},
		"in another Library folder": {origin: "imported", added: time.Minute, folder: 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := setup(t)
			lf := folderAt(t, w.s, w.lib)
			st := mediafiles.PlanStep{SourceFile: filepath.Join(w.dl, "gone", "a.mkv"), TargetPath: filepath.Join(w.lib, "Dune", "a.mkv"),
				TargetSlotIDs: []int64{w.slotID}, Method: "hardlink", Move: true}
			write(t, st.TargetPath, 10)
			fi, err := os.Stat(st.TargetPath)
			if err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			if c.origin != "" {
				recordFile(t, w.s, w.lib, st, c.origin, began.Add(c.added))
			}
			lf.ID += c.folder
			prior := &mediafiles.Import{Meta: database.Meta{CreatedAt: began, UpdatedAt: began.Add(time.Hour)}, Plan: []mediafiles.PlanStep{st},
				Result: []mediafiles.PlaceResult{{SourceFile: st.SourceFile, Outcome: "placing", MoveSize: 10, MoveMod: fi.ModTime().UnixNano()}}}
			(&Importer{Store: w.s}).restoreMoves(ctx, lf, prior)
			if exists(st.TargetPath) != c.stays || exists(st.SourceFile) == c.stays {
				t.Errorf("in the Library %v, back in the download %v", exists(st.TargetPath), exists(st.SourceFile))
			}
		})
	}
}

// recordFile writes down the file a step put in the Library.
func recordFile(t *testing.T, s *database.Store, lib string, st mediafiles.PlanStep, origin string, at time.Time) (id int64) {
	t.Helper()
	rel, err := filepath.Rel(lib, st.TargetPath)
	if err != nil {
		t.Fatal(err)
	}
	ids := st.TargetSlotIDs
	if origin == "found" {
		ids = []int64{}
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		f := &mediafiles.File{SlotIDs: ids, RelativePath: filepath.ToSlash(rel), Size: 10, AddedAt: at, Languages: []string{},
			MediaInfo: map[string]any{}, Origin: origin, PlacedBy: "none", Role: "main", State: "present"}
		if err := tx.QueryRow("SELECT version_id FROM slots WHERE id = ?", st.TargetSlotIDs[0]).Scan(&f.VersionID); err != nil {
			return err
		}
		id, err = database.Insert(tx, "files", f, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func presentAt(t *testing.T, s *database.Store, lib, path string) (n int) {
	t.Helper()
	rel, err := filepath.Rel(lib, path)
	if err == nil {
		err = s.Read().QueryRow("SELECT count(*) FROM files WHERE state = 'present' AND relative_path = ?", filepath.ToSlash(rel)).Scan(&n)
	}
	if err != nil {
		t.Fatal(err)
	}
	return n
}
