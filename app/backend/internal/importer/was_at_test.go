package importer

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestWasAt(t *testing.T) {
	for _, c := range []struct {
		rel, was string
		held     bool
	}{
		{HoldingDir + "/2026-12-01/Film (2024)/a.mkv", "Film (2024)/a.mkv", true},
		{HoldingDir + "/2026-12-01/Film (2024)/a.mkv.12", "Film (2024)/a.mkv", true},
		{HoldingDir + "/2026-12-01/Show/S 01/Ep 1.5.mkv", "Show/S 01/Ep 1.5.mkv", true},
		{GoneDir + "/2026-12-01/Film (2024)/a.mkv~7", "Film (2024)/a.mkv", false},
		{"Film (2024)/a.mkv#replaced-7", "Film (2024)/a.mkv", false},
		{"Film (2024)/a.mkv", "Film (2024)/a.mkv", false},
		{HoldingDir, HoldingDir, false},
	} {
		if was, held := WasAt(c.rel, 7); was != c.was || held != c.held {
			t.Errorf("WasAt(%q) = %q, %v", c.rel, was, held)
		}
	}
}

// Replacing a file by hand is on record as an upgrade, as an automatic one
// is, and WasAt reads back where the real holding move took it from.
func TestByHandReplaceNamesOldFile(t *testing.T) {
	w := showSetup(t, nil)
	ctx := context.Background()
	src := filepath.Join(w.dl, ep(3))
	write(t, src, 2048)
	im := &Importer{Store: w.s, SavePath: w.dl}
	last := func() mediafiles.Import {
		t.Helper()
		imps, err := database.Select[mediafiles.Import](ctx, w.s.Read(), "imports", "mode = 'by_hand' ORDER BY id DESC LIMIT 1")
		if err != nil || len(imps) != 1 {
			t.Fatal(imps, err)
		}
		return imps[0]
	}
	res, err := im.ImportByHand(ctx, []ByHandItem{{Path: src, SlotID: w.slots[3], Mode: "copy"}}, domain.System)
	if err != nil || res[0].Outcome != "placed" {
		t.Fatalf("first import %+v %v", res, err)
	}
	if id := last().Plan[0].ReplacesFileID; id != nil {
		t.Fatalf("the first file replaces %d", *id)
	}
	old := *w.slot(t, 3).FileID
	rel := w.file(t, old).RelativePath
	write(t, src, 4096)
	res, err = im.ImportByHand(ctx, []ByHandItem{{Path: src, SlotID: w.slots[3], Mode: "copy", Replace: true}}, domain.System)
	if err != nil || res[0].Outcome != "placed" {
		t.Fatalf("replace %+v %v", res, err)
	}
	if id := last().Plan[0].ReplacesFileID; id == nil || *id != old {
		t.Fatalf("the replacement names %v, want %d", id, old)
	}
	if was, held := WasAt(w.file(t, old).RelativePath, old); was != rel || !held {
		t.Fatalf("held at %q reads as %q, %v; want %q", w.file(t, old).RelativePath, was, held, rel)
	}
}

// A real import of one file for two episodes is on record as replacing both
// single files, and WasAt reads back where each was.
func TestDoubleEpisodeNamesBothOldFiles(t *testing.T) {
	w := showSetup(t, []int{1, 2}, "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS.mkv")
	ctx := context.Background()
	var olds []int64
	var rels []string
	for _, n := range []int{1, 2} {
		id, rel := oldDouble(t, w, "Copper.Valley.S01E0"+strconv.Itoa(n)+".720p.HDTV.x264-OLD")
		execAll(t, w.s, []any{"UPDATE files SET slot_ids = json_array(?) WHERE id = ?", w.slots[n], id})
		olds, rels = append(olds, id), append(rels, rel)
	}
	execAll(t, w.s, []any{"UPDATE slots SET file_id = ? WHERE id = ?", olds[0], w.slots[1]})
	imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	st := imp.Plan[0]
	if st.ReplacesFileID == nil || *st.ReplacesFileID != olds[0] || !slices.Equal(st.ReplacesMore, olds[1:]) {
		t.Fatalf("replaces %v and %v, want %v", st.ReplacesFileID, st.ReplacesMore, olds)
	}
	for i, id := range olds {
		if was, held := WasAt(w.file(t, id).RelativePath, id); was != rels[i] || !held {
			t.Errorf("file %d was at %q (%v), want %q", i, was, held, rels[i])
		}
	}
}
