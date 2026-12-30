package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sizedMKV writes a small Matroska file with sound whose video track is w by h.
func sizedMKV(t *testing.T, path string, w, h int) {
	t.Helper()
	video := append(el([]byte{0xb0}, byte(w>>8), byte(w)), el([]byte{0xba}, byte(h>>8), byte(h))...)
	track := append(append(el([]byte{0x83}, 1), el([]byte{0x86}, []byte("V_AV1")...)...), el([]byte{0xe0}, video...)...)
	audio := append(el([]byte{0x83}, 2), el([]byte{0x86}, []byte("A_AAC")...)...)
	data := append(el([]byte{0x1a, 0x45, 0xdf, 0xa3}, el([]byte{0x42, 0x82}, []byte("matroska")...)...),
		el([]byte{0x18, 0x53, 0x80, 0x67}, el([]byte{0x16, 0x54, 0xae, 0x6b}, append(el([]byte{0xae}, track...), el([]byte{0xae}, audio...)...)...)...)...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mixedPack(t *testing.T, allowSD bool) showWorld {
	t.Helper()
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	sizedMKV(t, filepath.Join(w.dl, packName, ep(1)), 640, 480)
	sizedMKV(t, filepath.Join(w.dl, packName, ep(2)), 1920, 1080)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var pr mediafiles.PickRules
		if err := database.Get(context.Background(), tx, "pick_rules", 1, &pr); err != nil {
			return err
		}
		for i, s := range pr.Body.Steps {
			if strings.HasPrefix(s.Quality, "sd_") {
				pr.Body.Steps[i].Allowed = allowSD
			}
			if s.Quality == "1080p_web" {
				pr.Body.Steps[i].Allowed = true
			}
		}
		pr.Body.GoodEnoughAt = "1080p_web"
		if err := database.Update(tx, "pick_rules", &pr, domain.System); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE versions SET pick_rules_id = 1"); err != nil {
			return err
		}
		fi, err := os.Stat(filepath.Join(w.dl, packName, ep(1)))
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', ?), json_object('name', ?, 'size', ?))`,
			packName+"/"+ep(1), fi.Size(), packName+"/"+ep(2), fi.Size())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestImportMixedPackTakesTheLowerFileAsWhatItIs(t *testing.T) {
	w := mixedPack(t, true)
	im := &Importer{Store: w.s}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	sl := w.slot(t, 1)
	if sl.State != mediafiles.SlotBetterWanted || sl.GoodEnough || sl.FileID == nil {
		t.Fatalf("E1 slot %+v", sl)
	}
	var f mediafiles.File
	if err := database.Get(context.Background(), w.s.Read(), "files", *sl.FileID, &f); err != nil {
		t.Fatal(err)
	}
	if f.Quality.Resolution != 480 || f.ReleaseName == nil || strings.Contains(*f.ReleaseName, "1080p") || strings.Contains(f.RelativePath, "1080p") {
		t.Fatalf("E1 file %+v %v", f.Quality, f.RelativePath)
	}
	if sl := w.slot(t, 2); sl.State != mediafiles.SlotInLibrary || !sl.GoodEnough {
		t.Fatalf("E2 slot %+v", sl)
	}
	// The same pack is not the better copy of the episode it just filled.
	rel := w.release(t)
	ids, _ := rel.Verdict["turned_down_slot_ids"].([]any)
	if rel.State == "turned_down" || !slices.Equal(ids, []any{float64(w.slots[1])}) {
		t.Fatalf("release %s %v", rel.State, rel.Verdict)
	}
}

func TestImportMixedPackStillRefusesWhatTheRulesDoNotAllow(t *testing.T) {
	w := mixedPack(t, false)
	im := &Importer{Store: w.s}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "partly_done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	if sl := w.slot(t, 1); sl.FileID != nil || sl.State != mediafiles.SlotRejected {
		t.Fatalf("E1 slot %+v", sl)
	}
}

func TestSizedName(t *testing.T) {
	for in, want := range map[string]string{
		"Show.S01E01.1080p.WEB":          "Show.S01E01.480p.WEB",
		"Show - 001 [BD 1920x1080]":      "Show - 001 [BD 480p]",
		"Show.S01E01.2160p.UHD.BluRay":   "Show.S01E01.480p.BluRay",
		"Show 4kids S01E01":              "Show 4kids S01E01",
		"Copper Valley - S01E01 - Flood": "Copper Valley - S01E01 - Flood",
	} {
		if got := sizedName(in, 480); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

// putOld gives E1 a copy in place named old.
func putOld(t *testing.T, w showWorld, old string) int64 {
	t.Helper()
	var id int64
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		rp := w.folder + "/Season 1/" + old + ".mkv"
		write(t, filepath.Join(w.lib, filepath.FromSlash(rp)), 100)
		f := &mediafiles.File{SlotIDs: []int64{w.slots[1]}, VersionID: w.vID, RelativePath: rp, Size: 100, Languages: []string{}, MediaInfo: map[string]any{},
			ReleaseName: &old, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		var err error
		if id, err = database.Insert(tx, "files", f, domain.System); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", id, w.slots[1])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Like Sonarr, the lower file replaces a copy in place only when it is better
// than that copy; an equal or better copy stays.
func TestImportMixedPackReplacesOnlyAWorseCopy(t *testing.T) {
	for _, c := range []struct {
		old     string
		replace bool
	}{{"Copper.Valley.S01E01.TELESYNC-OLD", true}, {"Copper.Valley.S01E01.DVDRip-OLD", false}} {
		t.Run(c.old, func(t *testing.T) {
			w := mixedPack(t, true)
			setFake(t, w.s, "import_size_floors", "false")
			oldID := putOld(t, w, c.old)
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			sl := w.slot(t, 1)
			if replaced := sl.FileID != nil && *sl.FileID != oldID; replaced != c.replace {
				t.Fatalf("replaced %v, want %v: %+v", replaced, c.replace, sl)
			}
		})
	}
}

func TestBeatsCopiesUnknownStays(t *testing.T) {
	rules := mediafiles.GoodEveryday()
	if beatsCopies(rules, "sd_tv", []mediafiles.File{{RelativePath: "x/strange.mkv", MediaInfo: map[string]any{}}}) {
		t.Fatal("a copy of unknown quality was replaced")
	}
	if !beatsCopies(rules, "sd_tv", nil) {
		t.Fatal("an empty episode was not filled")
	}
}
