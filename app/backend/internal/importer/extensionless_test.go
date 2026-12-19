package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestExtensionlessEpisode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "The.Agency.S01E02.1080p.WEB-DL")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "fqtpWynRLEXuPhir")
	sizedMKV(t, source, 1920, 1080)
	target := ShowTarget{LibraryPath: t.TempDir(), FolderName: "The Agency", Show: mediafiles.TitleRef{Name: "The Agency"}, Order: mediafiles.OrderAired, Episodes: []Episode{{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 1, Episode: 2}, SlotID: 12, Wanted: true}}}
	candidates := []Candidate{{Path: source, Size: 1000}}
	step := PlanEpisodes(candidates, target)[0]
	if step.Method != "hardlink" || filepath.Ext(step.TargetPath) != ".mkv" || step.SourceFile != source || len(step.TargetSlotIDs) != 1 || step.TargetSlotIDs[0] != 12 {
		t.Fatalf("single video: %+v", step)
	}
	other := filepath.Join(dir, "aefDvyo1Kfoym8R4")
	sizedMKV(t, other, 1920, 1080)
	for _, s := range PlanEpisodes(append(candidates, Candidate{Path: other, Size: 1000}), target) {
		if s.Method == "hardlink" {
			t.Fatalf("ambiguous videos: %+v", s)
		}
	}
	if err := os.WriteFile(source, []byte("not a movie"), 0600); err != nil {
		t.Fatal(err)
	}
	if s := PlanEpisodes(candidates, target)[0]; s.Method != "skip" {
		t.Fatalf("unknown file: %+v", s)
	}
}

func TestFinishedExtensionlessEpisodeImport(t *testing.T) {
	const name = "fqtpWynRLEXuPhir"
	w := releaseWorld(t, "Copper.Valley.S01E02.1080p.WEB-DL", []int{2}, name)
	src := filepath.Join(w.dl, packName, name)
	data, err := os.ReadFile("../mediafiles/testdata/intact.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen=json_set(files_seen,'$[0].size',?) WHERE id=?", len(data), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runImport(t, w)
	f := importedFile(t, w, 2)
	if filepath.Ext(f.RelativePath) != ".mkv" {
		t.Fatal(f.RelativePath)
	}
	if _, err := os.Stat(filepath.Join(w.lib, f.RelativePath)); err != nil {
		t.Fatal(err)
	}
}

func TestExtensionlessManualImport(t *testing.T) {
	w := showSetup(t, nil)
	dir := t.TempDir()
	src := filepath.Join(dir, "somevideo")
	for _, tc := range []struct{ name, handler, codec string }{{"somevideo", "vide", "hvc1"}, {"someaudio", "soun", "mp4a"}} {
		data := append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), audioMP4Box("moov", audioMP4Track(tc.handler, tc.codec, "und"))...)
		if err := os.WriteFile(filepath.Join(dir, tc.name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	im := &Importer{Store: w.s, SavePath: dir}
	scan, err := im.ScanByHand(context.Background(), dir)
	if err != nil || len(scan.Files) != 1 || scan.Files[0].Path != src {
		t.Fatalf("scan %+v: %v", scan, err)
	}
	result, err := im.ImportByHand(context.Background(), []ByHandItem{{Path: src, SlotID: w.slots[2]}}, domain.System)
	if err != nil || len(result) != 1 || result[0].Outcome != "placed" || filepath.Ext(result[0].Target) != ".mp4" {
		t.Fatalf("manual import %+v: %v", result, err)
	}
}
