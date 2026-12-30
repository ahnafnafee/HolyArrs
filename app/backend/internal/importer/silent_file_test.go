package importer

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3089: a movie without sound waits in Review, whatever language is wanted,
// and a copy that is in place stays there.
func TestMovieWithoutSoundWaitsInReview(t *testing.T) {
	const base = "Dune.Part.Two.2024.GERMAN.1080p.WEB.H264-HOLYARRS"
	for name, old := range map[string]string{"nothing in place": "", "over a copy in place": "Dune.Part.Two.2024.720p.HDTV.x264-OTHER"} {
		for _, german := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, German wanted %v", name, german), func(t *testing.T) {
				w, releaseID, oldID := upgradeWorld(t, base, base, old)
				replaceDownloadWithAudioMP4(t, w, base)
				if german {
					wantGerman(t, w.s)
				}
				imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
				if err != nil || imp.State == "done" || len(imp.Plan) != 1 || imp.Plan[0].Method != "refuse" || imp.Plan[0].Why[len(imp.Plan[0].Why)-1] != noAudioWhy {
					t.Fatalf("import %+v %v", imp, err)
				}
				sl := slotOf(t, w)
				if sl.State != mediafiles.SlotNeedsADecision || (sl.FileID != nil) != (old != "") || old != "" && *sl.FileID != oldID {
					t.Fatalf("slot %+v", sl)
				}
				if old != "" {
					if _, err := os.Stat(filepath.Join(w.lib, "Dune - Part Two (2024)", old+".mkv")); err != nil {
						t.Fatal("the copy in place was touched:", err)
					}
				}
				var rel domain.Release
				if err := database.Get(context.Background(), w.s.Read(), "releases", releaseID, &rel); err != nil || rel.State == "turned_down" {
					t.Fatalf("release %s %v", rel.State, err)
				}
			})
		}
	}
}

// With the fake checks off, a file without sound comes in as before, but is not
// good enough where a language is wanted.
func TestMovieWithoutSoundPlacedStaysWanted(t *testing.T) {
	const base = "Dune.Part.Two.2024.GERMAN.1080p.WEB.H264-HOLYARRS"
	for _, german := range []bool{false, true} {
		w, _, _ := upgradeWorld(t, base, base, "")
		replaceDownloadWithAudioMP4(t, w, base)
		setFake(t, w.s, "refuse_tiny_releases", "false")
		want := mediafiles.SlotInLibrary
		if german {
			wantGerman(t, w.s)
			want = mediafiles.SlotBetterWanted
		}
		if imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
			t.Fatalf("import %+v %v", imp, err)
		}
		if sl := slotOf(t, w); sl.FileID == nil || sl.GoodEnough == german || sl.State != want {
			t.Fatalf("German wanted %v: slot %+v", german, sl)
		}
	}
}

// Of a pack, only the episode without sound waits, and the copy it has stays.
func TestEpisodeWithoutSoundWaitsInReview(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	replaceShowDownloadWithAudioMP4(t, w, ep(1))
	replaceShowDownloadWithAudioMP4(t, w, ep(2), "de")
	wantGerman(t, w.s)
	files, err := os.ReadDir(filepath.Join(w.dl, packName))
	if err != nil || len(files) != 2 {
		t.Fatalf("%v %v", files, err)
	}
	oldRel := w.folder + "/Season 01/Copper.Valley.S01E01.720p.HDTV.x264-OLD.mkv"
	write(t, filepath.Join(w.lib, filepath.FromSlash(oldRel)), 100)
	old := &mediafiles.File{SlotIDs: []int64{w.slots[1]}, VersionID: w.vID, RelativePath: oldRel, Size: 100, AddedAt: time.Now().Add(-time.Hour),
		Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := database.Insert(tx, "files", old, domain.System); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", old.ID, w.slots[1]); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', 1), json_object('name', ?, 'size', 1))",
			packName+"/"+files[0].Name(), packName+"/"+files[1].Name())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t, 1); sl.FileID == nil || *sl.FileID != old.ID || sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("episode without sound %+v", sl)
	}
	if _, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(oldRel))); err != nil {
		t.Fatal("the copy in place was touched:", err)
	}
	if sl := w.slot(t, 2); sl.FileID == nil || sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("episode with sound %+v", sl)
	}
}

// By hand a person still brings a silent film in.
func TestByHandImportTakesAFileWithoutSound(t *testing.T) {
	w := showSetup(t, nil)
	dir := t.TempDir()
	src := filepath.Join(dir, "Copper.Valley.S01E02.1080p.WEB.H264-GRP.mp4")
	data := append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), audioMP4Box("moov", bytes.Clone(audioMP4Track("vide", "hvc1", "und")))...)
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := (&Importer{Store: w.s, SavePath: dir}).ImportByHand(context.Background(), []ByHandItem{{Path: src, SlotID: w.slots[2]}}, domain.System)
	if err != nil || len(got) != 1 || got[0].Outcome != "placed" {
		t.Fatalf("%+v %v", got, err)
	}
}

// With the fake checks off, an episode comes in as before too.
func TestEpisodeWithoutSoundPlacedWithChecksOff(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	replaceShowDownloadWithAudioMP4(t, w, ep(1))
	setFake(t, w.s, "refuse_tiny_releases", "false")
	if imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	if sl := w.slot(t, 1); sl.FileID == nil {
		t.Fatalf("slot %+v", sl)
	}
}

// A Version that asks for a language says why in plain words, and with Turn
// down downloads with the wrong audio on, the next Release is looked for.
func TestWithoutSoundForAVersionLanguage(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	for _, down := range []bool{false, true} {
		w, releaseID, _ := upgradeWorld(t, base, base, "")
		replaceDownloadWithAudioMP4(t, w, base)
		setVersionAudio(t, w, "it")
		why, state := noAudioWhy, mediafiles.SlotNeedsADecision
		if down {
			turnDownWrongAudio(t, w.s)
			why, state = "wrong audio language: the file has no audio track; this Version asks for it", mediafiles.SlotRejected
		}
		var again []int64
		im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
		imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
		if err != nil || len(imp.Plan) != 1 || imp.Plan[0].Why[len(imp.Plan[0].Why)-1] != why {
			t.Fatalf("turn down %v: import %+v %v", down, imp, err)
		}
		var rel domain.Release
		if err := database.Get(context.Background(), w.s.Read(), "releases", releaseID, &rel); err != nil {
			t.Fatal(err)
		}
		if sl := slotOf(t, w); sl.State != state || sl.FileID != nil || (rel.State == "turned_down") != down || (len(again) == 1) != down {
			t.Fatalf("turn down %v: slot %s release %s again %v", down, sl.State, rel.State, again)
		}
	}
}

// A watched folder leaves a file without sound for a person.
func TestWatchedFolderLeavesAFileWithoutSound(t *testing.T) {
	w := showSetup(t, nil)
	drop := t.TempDir()
	put := func(n int, tracks ...[]byte) string {
		p := filepath.Join(drop, strings.TrimSuffix(ep(n), ".mkv")+".mp4")
		data := append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), audioMP4Box("moov", bytes.Join(append([][]byte{audioMP4Track("vide", "hvc1", "und")}, tracks...), nil))...)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		_ = os.Chtimes(p, old, old)
		return p
	}
	silent, sound := put(1), put(2, audioMP4Track("soun", "mp4a", "en"))
	if _, err := SaveWatchFolders(context.Background(), w.s, []string{drop}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := (&Importer{Store: w.s}).WatchPass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(silent); err != nil || w.slot(t, 1).FileID != nil {
		t.Fatalf("the file without sound was taken: %v", err)
	}
	if _, err := os.Stat(sound); !os.IsNotExist(err) || w.slot(t, 2).FileID == nil {
		t.Fatalf("the file with sound was left: %v", err)
	}
	// With the fake checks off, the next pass takes it.
	setFake(t, w.s, "refuse_tiny_releases", "false")
	if err := (&Importer{Store: w.s}).WatchPass(context.Background()); err != nil || w.slot(t, 1).FileID == nil {
		t.Fatalf("still left with the checks off: %v", err)
	}
}

// An episode without sound that is also smaller than its pack says is not told
// to be imported.
func TestEpisodeWithoutSoundInAMixedPack(t *testing.T) {
	w := mixedPack(t, true)
	src := filepath.Join(w.dl, packName, ep(1))
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	// The same small file, its audio track (type 2) turned into subtitles (17).
	data = bytes.Replace(data, append(el([]byte{0x83}, 2), 0x86), append(el([]byte{0x83}, 17), 0x86), 1)
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if !mediafiles.NoAudioTrack(InspectFacts(src, "")) {
		t.Fatalf("the file still has sound: %v", InspectFacts(src, ""))
	}
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range imp.Plan {
		if why := strings.Join(st.Why, "; "); st.SourceFile == src && (st.Method != "refuse" || strings.Contains(why, "imported as")) {
			t.Fatalf("step %s: %s", st.Method, why)
		}
	}
	if sl := w.slot(t, 1); sl.FileID != nil || sl.State != mediafiles.SlotRejected {
		t.Fatalf("slot %+v", sl)
	}
	if sl := w.slot(t, 2); sl.FileID == nil {
		t.Fatalf("the good episode was not placed: %+v", sl)
	}
}

// The same setting looks for the next Release of an episode.
func TestEpisodeWithoutSoundIsTurnedDownWhenAsked(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	replaceShowDownloadWithAudioMP4(t, w, ep(1))
	setShowVersionAudio(t, w, "en")
	turnDownWrongAudio(t, w.s)
	var again []int64
	im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t, 1); sl.State != mediafiles.SlotRejected || len(again) != 1 {
		t.Fatalf("slot %s again %v", sl.State, again)
	}
}
