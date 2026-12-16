package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// replacedCalls records what OnReplaced was told.
type replacedCalls [][2]string

func (r *replacedCalls) hook(_ context.Context, root, rel string) {
	*r = append(*r, [2]string{root, rel})
}

// An upgrade tells OnReplaced the Library folder and the old file's path
// there before it was replaced, so the torrent that gave it can be found;
// a dry run tells it nothing.
func TestUpgradeCallsOnReplacedWithOldPath(t *testing.T) {
	w, _, _ := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
		"Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
	ctx := context.Background()
	var got replacedCalls
	if _, err := (&Importer{Store: w.s, OnReplaced: got.hook}).Import(ctx, w.dlID, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("dry run called the hook: %v", got)
	}
	if _, err := (&Importer{Store: w.s, OnReplaced: got.hook}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	want := [2]string{w.lib, "Dune - Part Two (2024)/Dune.Part.Two.2024.720p.HDTV.x264-OTHER.mkv"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

func TestEpisodeUpgradeCallsOnReplaced(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	ctx := context.Background()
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
	var got replacedCalls
	if imp, err := (&Importer{Store: w.s, OnReplaced: got.hook}).Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	if len(got) != 1 || got[0] != [2]string{w.lib, rel} {
		t.Fatalf("calls %v", got)
	}
}

func TestUpgradeCallsOnReplacedFilesWithPreRemovalInfo(t *testing.T) {
	w, _, _ := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
		"Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
	ctx := context.Background()
	var batches [][]ReplacedFile
	im := &Importer{
		Store: w.s,
		OnReplacedFiles: func(_ context.Context, files []ReplacedFile) {
			batches = append(batches, files)
		},
	}
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || len(batches[0]) != 1 {
		t.Fatalf("expected 1 batch of 1 replaced file, got %+v", batches)
	}
	rf := batches[0][0]
	if rf.Info == nil || rf.Size <= 0 || rf.TitleID <= 0 {
		t.Fatalf("expected pre-removal Info, Size, and TitleID; got %+v", rf)
	}
}
