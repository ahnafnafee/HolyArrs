package importer

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// With delete at once on, an upgrade leaves no old copy anywhere.
func TestUpgradeDeletesOldCopyAtOnce(t *testing.T) {
	for _, on := range []bool{false, true} {
		w, _, _ := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
			"Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
		ctx := context.Background()
		rules := DefaultFileRules()
		rules.DeleteAtOnce = on
		if err := SaveFileRules(ctx, w.s, rules, domain.System); err != nil {
			t.Fatal(err)
		}
		if imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "done" {
			t.Fatalf("%v %+v", err, imp)
		}
		var said int
		if err := w.s.ReadEvents().QueryRowContext(ctx, "SELECT count(*) FROM events WHERE kind = 'file_replaced' AND json_extract(data, '$.deleted') = 1").Scan(&said); err != nil || (said == 1) != on {
			t.Fatalf("at once %v: Event says deleted %d times (%v)", on, said, err)
		}
		old := 0
		_ = filepath.WalkDir(w.lib, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && d.Name() == "Dune.Part.Two.2024.720p.HDTV.x264-OTHER.mkv" {
				old++
			}
			return nil
		})
		if want := map[bool]int{false: 1, true: 0}[on]; old != want {
			t.Fatalf("at once %v: %d old copies", on, old)
		}
	}
}

// An episode upgrade deletes at once too.
func TestEpisodeUpgradeDeletesOldCopyAtOnce(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	ctx := context.Background()
	rules := DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := SaveFileRules(ctx, w.s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	old := "Copper.Valley.S01E01.720p.HDTV.x264-OLD"
	rel := "Copper Valley (2025)/Season 1/" + old + ".mkv"
	write(t, filepath.Join(w.lib, filepath.FromSlash(rel)), 100)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		f := &mediafiles.File{SlotIDs: []int64{w.slots[1]}, VersionID: w.vID, RelativePath: rel, Size: 100, AddedAt: time.Now().Add(-time.Hour),
			Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &old, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		id, err := database.Insert(tx, "files", f, domain.System)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", id, w.slots[1])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	var held int
	if err := w.s.Read().QueryRowContext(ctx, "SELECT count(*) FROM files WHERE relative_path LIKE ?", HoldingDir+"/%").Scan(&held); err != nil || held != 0 {
		t.Fatalf("held %d %v", held, err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.lib, HoldingDir, "*", "*", "*", "*.mkv")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// A replace by hand deletes the old copy at once and says so.
func TestByHandReplaceDeletesAtOnce(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	rules := DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := SaveFileRules(ctx, w.s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	im := &Importer{Store: w.s}
	if imp, err := im.Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("first import %+v %v", imp, err)
	}
	old := slot308(t, w)
	loose := t.TempDir()
	src := filepath.Join(loose, "Dune.Part.Two.2024.2160p.WEB-DL.mkv")
	write(t, src, 4096)
	im.SavePath = loose
	res, err := im.ImportByHand(ctx, []ByHandItem{{Path: src, SlotID: w.slotID, Replace: true}}, domain.System)
	if err != nil || res[0].Outcome != "placed" {
		t.Fatalf("replace: %+v %v", res, err)
	}
	var gone mediafiles.File
	_ = database.Get(ctx, w.s.Read(), "files", *old.FileID, &gone)
	if gone.State != "gone" {
		t.Fatalf("old row %+v", gone)
	}
	if left, _ := filepath.Glob(filepath.Join(w.lib, HoldingDir, "*", "*", "*", "*")); len(left) != 0 {
		t.Fatalf("left in holding: %v", left)
	}
	es, _, _ := w.s.Events(ctx, database.EventFilter{Kinds: []string{"file_replaced"}})
	if len(es) != 1 || es[0].Data["deleted"] != true {
		t.Fatalf("replaced events %+v", es)
	}
}
