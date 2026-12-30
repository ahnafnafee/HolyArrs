package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Include audio so the silent-video check doesn't mask the size decision.
func frameMKV(t *testing.T, path string, w, h, shown int) {
	t.Helper()
	video := append(el([]byte{0xb0}, byte(w>>8), byte(w)), el([]byte{0xba}, byte(h>>8), byte(h))...)
	if shown > 0 {
		video = append(video, el([]byte{0x54, 0xb0}, byte(shown>>8), byte(shown))...)
	}
	track := append(append(el([]byte{0x83}, 1), el([]byte{0x86}, []byte("V_AV1")...)...), el([]byte{0xe0}, video...)...)
	audio := append(el([]byte{0x83}, 2), el([]byte{0x86}, []byte("A_AAC")...)...)
	tracks := append(el([]byte{0xae}, track...), el([]byte{0xae}, audio...)...)
	data := append(el([]byte{0x1a, 0x45, 0xdf, 0xa3}, el([]byte{0x42, 0x82}, []byte("matroska")...)...),
		el([]byte{0x18, 0x53, 0x80, 0x67}, el([]byte{0x16, 0x54, 0xae, 0x6b}, tracks...)...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The size a claim is checked against keeps the sizes between the quality
// classes; the class a file is judged by stays Info.Resolution.
func TestPictureSizeAndClass(t *testing.T) {
	for _, c := range []struct {
		w, h, shown, size, class int
	}{
		{0, 0, 0, 0, 0},
		{640, 480, 0, 480, 480},
		{720, 480, 853, 480, 480},
		{960, 540, 0, 540, 480},
		{960, 400, 0, 540, 480},
		{720, 576, 1024, 576, 576},
		{720, 436, 1018, 576, 576},
		{1280, 720, 0, 720, 720},
		{1280, 536, 0, 720, 720},
		{1920, 1080, 0, 1080, 1080},
		{1920, 800, 0, 1080, 1080},
		{1440, 1080, 1920, 1080, 1080},
		{2048, 858, 0, 1080, 1080},
		{2560, 1440, 0, 1440, 1080},
		{2560, 1072, 0, 1440, 1080},
		{3840, 2160, 0, 2160, 2160},
		{3840, 1600, 0, 2160, 2160},
		{7680, 4320, 0, 4320, 2160},
		{7680, 3200, 0, 4320, 2160},
	} {
		p := picture{w: c.w, h: c.h, shown: c.shown}
		if p.size() != c.size || p.class() != c.class {
			t.Errorf("%dx%d shown %d: size %d class %d, want %d %d", c.w, c.h, c.shown, p.size(), p.class(), c.size, c.class)
		}
		if p.class() != (mediafiles.Info{Width: c.w, Height: c.h, DisplayWidth: c.shown}).Resolution() {
			t.Errorf("%dx%d: the class is not Info.Resolution", c.w, c.h)
		}
	}
}

func frame(w, h, shown int) map[string]any {
	f := map[string]any{"width": w, "height": h}
	if shown > 0 {
		f["display_width"] = shown
	}
	return f
}

func TestLieWhyNamesTheFrameItRead(t *testing.T) {
	rules := mediafiles.PickRulesBody{}
	uhd := "Dune.Part.Two.2024.2160p.WEB-DL.HDR.HEVC-GRP"
	for _, c := range []struct {
		name, rel string
		facts     map[string]any
		why       string
		smaller   bool
	}{
		// Exaggerated sizes: the Release name's sure size is checked first, the file name's without one.
		{uhd, uhd, frame(2560, 1440, 0), "file is 1440p (2560x1440), the Release name said 2160p", true},
		{uhd, "", frame(2560, 1440, 0), "file is 1440p (2560x1440), its file name said 2160p", true},
		{uhd, "Dune.Part.Two.2024.WEB-DL-GRP", frame(2560, 1440, 0), "file is 1440p (2560x1440), its file name said 2160p", true},
		{"Dune.Part.Two.2024.720p.WEB-DL-GRP", uhd, frame(2560, 1440, 0), "file is 1440p (2560x1440), the Release name said 2160p", true},
		{"Dune.Part.Two.2024.1440p.WEB-DL-GRP", "Dune.Part.Two.2024.1440p.WEB-DL-GRP", frame(1920, 1080, 0), "file is 1080p (1920x1080), the Release name said 1440p", true},
		{"Dune.Part.Two.2024.8K.WEB-DL-GRP", "Dune.Part.Two.2024.8K.WEB-DL-GRP", frame(3840, 2160, 0), "file is 2160p (3840x2160), the Release name said 4320p", true},
		{"Harbor.1080p.BluRay-GRP", "Harbor.1080p.BluRay-GRP", frame(720, 436, 1018), "file is 576p (720x436, shown as 1018x436), the Release name said 1080p", true},
		{"Harbor.1080p.BluRay-GRP", "", frame(720, 436, 1018), "file is 576p (720x436, shown as 1018x436), its file name said 1080p", true},
		// Honest sizes, cropped or not, and the classes in between.
		{"Dune.Part.Two.2024.1440p.WEB-DL-GRP", "Dune.Part.Two.2024.1440p.WEB-DL-GRP", frame(2560, 1440, 0), "", false},
		{"Dune.Part.Two.2024.1440p.WEB-DL-GRP", "", frame(2560, 1072, 0), "", false},
		{"Dune.Part.Two.2024.540p.WEB-DL-GRP", "Dune.Part.Two.2024.540p.WEB-DL-GRP", frame(960, 540, 0), "", false},
		{"Dune.Part.Two.2024.540p.WEB-DL-GRP", "", frame(960, 400, 0), "", false},
		{"Dune.Part.Two.2024.4320p.WEB-DL-GRP", "Dune.Part.Two.2024.4320p.WEB-DL-GRP", frame(7680, 4320, 0), "", false},
		{"Dune.Part.Two.2024.8K.WEB-DL-GRP", "", frame(7680, 3200, 0), "", false},
		{uhd, uhd, frame(3840, 1600, 0), "", false},
		{"Harbor.1080p.BluRay-GRP", "Harbor.1080p.BluRay-GRP", frame(1920, 800, 0), "", false},
		{"Harbor.576p.DVDRip-GRP", "Harbor.576p.DVDRip-GRP", frame(720, 436, 1018), "", false},
		// A file better than its name is never refused for it.
		{"Dune.Part.Two.2024.1080p.WEB-DL-GRP", "Dune.Part.Two.2024.1080p.WEB-DL-GRP", frame(3840, 2160, 0), "", false},
		// A sure Release size wins over the file name's, both ways.
		{uhd, "Dune.Part.Two.2024.1080p.WEB-DL-GRP", frame(1920, 1080, 0), "", false},
		// Without a header the two names are compared as before.
		{"Harbor.720p.BluRay-GRP", "Harbor.1080p.BluRay-GRP", nil, "file is 720p, name said 1080p", false},
		{"Harbor.720p.BluRay-GRP", "Harbor.1080p.BluRay-GRP", map[string]any{"width": 0, "height": 0}, "file is 720p, name said 1080p", false},
	} {
		why, smaller := lieWhy(c.name, c.rel, false, "", rules, c.facts)
		if why != c.why || smaller != c.smaller {
			t.Errorf("%s / %s %v: %q %v, want %q %v", c.name, c.rel, c.facts, why, smaller, c.why, c.smaller)
		}
		if lie := lieOf(c.name, c.rel, false, "", rules, c.facts); lie != why {
			t.Errorf("lieOf %q, lieWhy %q", lie, why)
		}
	}
}

func TestWithoutRulesName(t *testing.T) {
	line := "file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "
	for _, name := range []string{"4K", "copy in place", "Import 4K", `say "it is not allowed by the Pick rules "`} {
		if got := WithoutRulesName(notAllowedAs("file is 1440p (2560x1440), the Release name said 2160p", "1080p_web", name)); got != line+`""` {
			t.Errorf("%q: %q", name, got)
		}
	}
	for _, plain := range []string{"file is 1440p (2560x1440), the Release name said 2160p", "the copy in place is protected; choose another Version for an upgrade"} {
		if got := WithoutRulesName(plain); got != plain {
			t.Errorf("%q: %q", plain, got)
		}
	}
}

// pickOnly turns on only the steps named in the Pick rules of id, and names
// them, as a person's own rules ("4K") would be; a preset of that name gives
// the name up.
func pickOnly(tx *sql.Tx, id int64, name string, steps ...string) error {
	var pr mediafiles.PickRules
	if err := database.Get(context.Background(), tx, "pick_rules", id, &pr); err != nil {
		return err
	}
	for i, s := range pr.Body.Steps {
		pr.Body.Steps[i].Allowed = slices.Contains(steps, s.Quality)
	}
	pr.Body.GoodEnoughAt = steps[len(steps)-1]
	pr.Name, pr.Preset = name, false
	if _, err := tx.Exec("UPDATE pick_rules SET name = name || ' (preset)' WHERE name = ? AND id != ?", name, id); err != nil {
		return err
	}
	return database.Update(tx, "pick_rules", &pr, domain.System)
}

var only4K = []string{"2160p_web", "2160p_remux"}

type filmCase struct {
	file, rel   string
	w, h, shown int
	old         string
	steps       []string
}

// importFilm imports one real Matroska header as a movie under the named rules.
func importFilm(t *testing.T, c filmCase) (*mediafiles.Import, domain.Release, mediafiles.Slot) {
	t.Helper()
	w, relID, _ := upgradeWorld(t, c.file, c.rel, c.old)
	p := filepath.Join(w.dl, c.file+".mkv")
	frameMKV(t, p, c.w, c.h, c.shown)
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRow("SELECT pick_rules_id FROM versions").Scan(&id); err != nil {
			return err
		}
		if err := pickOnly(tx, id, "4K", c.steps...); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', ?))`, c.file+".mkv", fi.Size())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var r domain.Release
	if err := database.Get(context.Background(), w.s.Read(), "releases", relID, &r); err != nil {
		t.Fatal(err)
	}
	return imp, r, slotOf(t, w)
}

func TestFilmHeaderSizeAgainstItsName(t *testing.T) {
	uhd := "Dune.Part.Two.2024.2160p.WEB-DL.HDR.HEVC-GRP"
	t.Run("exaggerated", func(t *testing.T) {
		imp, r, sl := importFilm(t, filmCase{file: uhd, rel: uhd, w: 2560, h: 1440, steps: only4K})
		want := "file is 1440p (2560x1440), the Release name said 2160p"
		if imp.State != "rejected" || !slices.Contains(imp.Plan[0].Why, want) || r.State != "turned_down" || r.Verdict["turned_down_reason"] != want || sl.State != mediafiles.SlotRejected {
			t.Fatalf("import %s %v, release %s %v, slot %s", imp.State, imp.Plan[0].Why, r.State, r.Verdict, sl.State)
		}
	})
	t.Run("anamorphic", func(t *testing.T) {
		name := "Dune.Part.Two.2024.1080p.BluRay.x264-GRP"
		imp, r, _ := importFilm(t, filmCase{file: name, rel: name, w: 720, h: 436, shown: 1018, steps: []string{"sd_dvd", "1080p_bluray"}})
		if want := "file is 576p (720x436, shown as 1018x436), the Release name said 1080p"; imp.State != "rejected" || r.Verdict["turned_down_reason"] != want {
			t.Fatalf("import %s %v, release %v", imp.State, imp.Plan[0].Why, r.Verdict)
		}
	})
	// An honest 1440p file in an empty Slot follows the checks it always had: no
	// new refusal, even under rules that allow only 4K.
	t.Run("honest 1440p", func(t *testing.T) {
		name := "Dune.Part.Two.2024.1440p.WEB-DL.HDR.HEVC-GRP"
		imp, r, sl := importFilm(t, filmCase{file: name, rel: name, w: 2560, h: 1440, steps: only4K})
		if imp.State != "done" || r.State == "turned_down" || sl.FileID == nil {
			t.Fatalf("import %s %v, release %s, slot %+v", imp.State, imp.Plan[0].Why, r.State, sl)
		}
	})
	t.Run("cropped 4K", func(t *testing.T) {
		imp, _, sl := importFilm(t, filmCase{file: uhd, rel: uhd, w: 3840, h: 1600, steps: only4K})
		if imp.State != "done" || sl.FileID == nil {
			t.Fatalf("import %s %v", imp.State, imp.Plan[0].Why)
		}
	})
	// An honest file still meets the copy in place.
	t.Run("honest 1440p over a 4K copy", func(t *testing.T) {
		name := "Dune.Part.Two.2024.1440p.WEB-DL.HDR.HEVC-GRP"
		imp, _, sl := importFilm(t, filmCase{file: name, rel: name, w: 2560, h: 1440, old: "Dune.Part.Two.2024.2160p.WEB-DL.HDR.HEVC-OLD", steps: only4K})
		if imp.State == "done" || len(imp.Plan[0].Why) == 0 || !strings.Contains(imp.Plan[0].Why[len(imp.Plan[0].Why)-1], "copy in place") || sl.FileID == nil {
			t.Fatalf("import %s %v, slot %+v", imp.State, imp.Plan[0].Why, sl)
		}
	})
}

// showFrames makes a show download of files under the Release name rel, each
// frame w by h, judged by rules named name that allow steps.
func showFrames(t *testing.T, rel string, files []string, w, h int, name string, steps ...string) showWorld {
	t.Helper()
	var eps []int
	for i := range files {
		eps = append(eps, i+1)
	}
	sw := showSetup(t, eps)
	var seen []domain.SeenFile
	for _, f := range files {
		p := filepath.Join(sw.dl, packName, f)
		frameMKV(t, p, w, h, 0)
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, domain.SeenFile{Name: packName + "/" + f, Size: fi.Size()})
	}
	if err := sw.s.Write(context.Background(), func(tx *sql.Tx) error {
		if err := pickOnly(tx, 1, name, steps...); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE versions SET pick_rules_id = 1"); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE releases SET name = ?", rel); err != nil {
			return err
		}
		js, err := json.Marshal(seen)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE downloads SET files_seen = ?", string(js))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return sw
}

const (
	uhdEpisode = "Copper.Valley.S01E01.2160p.WEB-DL.HDR.HEVC-GRP"
	uhdPack    = "Copper.Valley.S01.2160p.WEB-DL.HDR.HEVC-GRP"
)

var uhdFiles = []string{"Copper.Valley.S01E01.2160p.WEB-DL.HDR.HEVC-GRP.mkv", "Copper.Valley.S01E02.2160p.WEB-DL.HDR.HEVC-GRP.mkv"}

// One episode's Release keeps the plain refusal whatever the rules allow.
func TestEpisodeHeaderSizeAgainstItsName(t *testing.T) {
	for _, steps := range [][]string{only4K, {"1080p_web", "2160p_web", "2160p_remux"}} {
		t.Run(strings.Join(steps, ","), func(t *testing.T) {
			sw := showFrames(t, uhdEpisode, []string{uhdEpisode + ".mkv"}, 2560, 1440, "4K", steps...)
			imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			want := "file is 1440p (2560x1440), the Release name said 2160p"
			if !slices.Contains(imp.Plan[0].Why, want) || sw.slot(t, 1).FileID != nil {
				t.Fatalf("import %s %v", imp.State, imp.Plan[0].Why)
			}
			if r := sw.release(t); r.Verdict["turned_down_reason"] != want {
				t.Fatalf("release %s %v", r.State, r.Verdict)
			}
		})
	}
}

func TestPackHeaderSizeAgainstItsName(t *testing.T) {
	plain := "file is 1440p (2560x1440), the Release name said 2160p"
	t.Run("allowed", func(t *testing.T) {
		sw := showFrames(t, uhdPack, uhdFiles, 2560, 1440, "4K", "1080p_web", "2160p_web", "2160p_remux")
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil || imp.State != "done" {
			t.Fatalf("import %+v %v", imp, err)
		}
		for i := range uhdFiles {
			sl := sw.slot(t, i+1)
			if sl.FileID == nil || !slices.Contains(imp.Plan[i].Why, "imported as 1080p, the pack's name says more") {
				t.Fatalf("E%d %+v %v", i+1, sl, imp.Plan[i].Why)
			}
			if f := sw.file(t, *sl.FileID); f.Quality.Resolution != 1080 || strings.Contains(f.RelativePath, "2160p") || f.MediaInfo["step"] != "1080p_web" {
				t.Fatalf("E%d file %+v %s %v", i+1, f.Quality, f.RelativePath, f.MediaInfo["step"])
			}
		}
	})
	for _, name := range []string{"4K", "Import 4K", "copy in place"} {
		t.Run("excluded by "+name, func(t *testing.T) {
			sw := showFrames(t, uhdPack, uhdFiles, 2560, 1440, name, only4K...)
			imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			want := plain + `; as 1080p web it is not allowed by the Pick rules "` + name + `"`
			for i := range uhdFiles {
				if sl := sw.slot(t, i+1); sl.FileID != nil || sl.State != mediafiles.SlotRejected || !slices.Contains(imp.Plan[i].Why, want) {
					t.Fatalf("E%d %s %v", i+1, sl.State, imp.Plan[i].Why)
				}
			}
			if r := sw.release(t); r.State != "turned_down" {
				t.Fatalf("release %s %v", r.State, r.Verdict)
			}
		})
	}
	// Allowed, but no better than the copy in place: the plain refusal, as the rules are not what stops it.
	t.Run("equal copy", func(t *testing.T) {
		sw := showFrames(t, uhdPack, uhdFiles, 2560, 1440, "4K", "1080p_web", "2160p_web", "2160p_remux")
		oldID := putOld(t, sw, "Copper.Valley.S01E01.1080p.WEB-DL.H264-OLD")
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if sl := sw.slot(t, 1); sl.FileID == nil || *sl.FileID != oldID || !slices.Contains(imp.Plan[0].Why, plain) {
			t.Fatalf("E1 %+v %v", sl, imp.Plan[0].Why)
		}
		if sl := sw.slot(t, 2); sl.FileID == nil || !slices.Contains(imp.Plan[1].Why, "imported as 1080p, the pack's name says more") {
			t.Fatalf("E2 %+v %v", sl, imp.Plan[1].Why)
		}
	})
	// An honest 1440p pack under rules that allow only 4K brings no new refusal.
	t.Run("honest 1440p", func(t *testing.T) {
		files := []string{"Copper.Valley.S01E01.1440p.WEB-DL.HEVC-GRP.mkv", "Copper.Valley.S01E02.1440p.WEB-DL.HEVC-GRP.mkv"}
		sw := showFrames(t, "Copper.Valley.S01.1440p.WEB-DL.HEVC-GRP", files, 2560, 1440, "4K", only4K...)
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil || imp.State != "done" {
			t.Fatalf("import %+v %v", imp, err)
		}
		for i := range files {
			if sl := sw.slot(t, i+1); sl.FileID == nil {
				t.Fatalf("E%d %+v %v", i+1, sl, imp.Plan[i].Why)
			}
		}
	})
}

// A 2160p pack whose files are named and measured 1440p: each file keeps its
// own 1440p name, so it is weighed by its class, 1080p.
func TestPackOfNamedSmallerFiles(t *testing.T) {
	files := []string{"Copper.Valley.S01E01.1440p.WEB-DL.HEVC-GRP.mkv", "Copper.Valley.S01E02.1440p.WEB-DL.HEVC-GRP.mkv"}
	plain := "file is 1440p (2560x1440), the Release name said 2160p"
	t.Run("allowed", func(t *testing.T) {
		sw := showFrames(t, uhdPack, files, 2560, 1440, "4K", "1080p_web", "2160p_web", "2160p_remux")
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil || imp.State != "done" {
			t.Fatalf("import %+v %v", imp, err)
		}
		for i := range files {
			sl := sw.slot(t, i+1)
			if sl.FileID == nil || !slices.Contains(imp.Plan[i].Why, "imported as 1080p, the pack's name says more") {
				t.Fatalf("E%d %+v %v", i+1, sl, imp.Plan[i].Why)
			}
			if f := sw.file(t, *sl.FileID); f.Quality.Resolution != 1080 || strings.Contains(f.RelativePath, "1440p") {
				t.Fatalf("E%d file %+v %s", i+1, f.Quality, f.RelativePath)
			}
		}
	})
	t.Run("excluded", func(t *testing.T) {
		sw := showFrames(t, uhdPack, files, 2560, 1440, "4K", only4K...)
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		want := plain + `; as 1080p web it is not allowed by the Pick rules "4K"`
		for i := range files {
			if sl := sw.slot(t, i+1); sl.FileID != nil || !slices.Contains(imp.Plan[i].Why, want) {
				t.Fatalf("E%d %s %v", i+1, sl.State, imp.Plan[i].Why)
			}
		}
	})
	// An honest 1440p pack is not taken by the pack exception over a better copy.
	t.Run("honest pack, better copy", func(t *testing.T) {
		sw := showFrames(t, "Copper.Valley.S01.1440p.WEB-DL.HEVC-GRP", files, 2560, 1440, "4K", "1080p_web", "2160p_web", "2160p_remux")
		oldID := putOld(t, sw, "Copper.Valley.S01E01.2160p.WEB-DL.HEVC-OLD")
		imp, err := (&Importer{Store: sw.s}).Import(context.Background(), sw.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if sl := sw.slot(t, 1); sl.FileID == nil || *sl.FileID != oldID || slices.Contains(imp.Plan[0].Why, "imported as 1080p, the pack's name says more") {
			t.Fatalf("E1 %+v %v", sl, imp.Plan[0].Why)
		}
	})
}

func TestRulesNamedForTheSaveFolderAreNoRetry(t *testing.T) {
	line := notAllowedAs("file is 1440p (2560x1440), the Release name said 2160p", "1080p_web", "HOLYARRS_SAVE_PATH")
	if CanImportAgain(line) {
		t.Fatalf("%q is taken for a retry", line)
	}
	if why := (&Importer{}).unreadReason(domain.Downloader{Name: "q"}, nil); !CanImportAgain(why) {
		t.Fatalf("%q is no retry", why)
	}
}
