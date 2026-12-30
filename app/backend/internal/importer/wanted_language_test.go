package importer

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// wantGerman gives every Version Pick rules that want German audio only.
func wantGerman(t *testing.T, s *database.Store) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		pr := &mediafiles.PickRules{Name: "German", Kinds: []string{"movie", "show"}, Body: mediafiles.GoodEveryday()}
		pr.Body.Language = mediafiles.LanguageRule{Wanted: []string{"de"}}
		id, err := database.Insert(tx, "pick_rules", pr, domain.System)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE versions SET pick_rules_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// slotsNotAgain are the Slots a Release is not grabbed for again.
func slotsNotAgain(t *testing.T, s *database.Store, releaseID int64) (ids []int64, why string) {
	t.Helper()
	var rel domain.Release
	if err := database.Get(context.Background(), s.Read(), "releases", releaseID, &rel); err != nil {
		t.Fatal(err)
	}
	if rel.State == "turned_down" {
		t.Fatalf("the release is turned down whole: %v", rel.Verdict)
	}
	list, _ := rel.Verdict["turned_down_slot_ids"].([]any)
	for _, id := range list {
		ids = append(ids, int64(id.(float64)))
	}
	why, _ = rel.Verdict["turned_down_reason"].(string)
	return ids, why
}

// A file just placed is good enough by the audio it holds, not by what its
// name says, and a release that lied is not grabbed for the Slot again.
func TestImportJudgesAudioByTheTracks(t *testing.T) {
	const pre = "Dune.Part.Two.2024."
	for _, c := range []struct {
		what, base string
		tracks     []string
		good       bool
	}{
		{"DUAL with German", pre + "DUAL.1080p.WEB.H264-HOLYARRS", []string{"de", "en"}, true},
		{"German, no word in the name", pre + "1080p.WEB.H264-HOLYARRS", []string{"de"}, true},
		{"German in the name only", pre + "GERMAN.1080p.WEB.H264-HOLYARRS", []string{"en"}, false},
		{"a track that names no language", pre + "GERMAN.1080p.WEB.H264-HOLYARRS", []string{"en", ""}, true},
	} {
		t.Run(c.what, func(t *testing.T) {
			w, releaseID, _ := upgradeWorld(t, c.base, c.base, "")
			replaceDownloadWithAudioMP4(t, w, c.base, c.tracks...)
			wantGerman(t, w.s)
			if imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
				t.Fatalf("import %+v %v", imp, err)
			}
			want := mediafiles.SlotInLibrary
			if !c.good {
				want = mediafiles.SlotBetterWanted
			}
			if sl := slotOf(t, w); sl.FileID == nil || sl.GoodEnough != c.good || sl.State != want {
				t.Fatalf("slot %+v, want %s", sl, want)
			}
			ids, why := slotsNotAgain(t, w.s, releaseID)
			if c.good && len(ids) != 0 || !c.good && (!slices.Equal(ids, []int64{w.slotID}) || why != "its file does not have the audio language asked for") {
				t.Fatalf("not again for %v: %q", ids, why)
			}
		})
	}
}

// A German pack with one English episode: only that one still wants a better
// copy, and the pack is not it.
func TestPackJudgesEachEpisodeByItsTracks(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	replaceShowDownloadWithAudioMP4(t, w, ep(1), "en")
	replaceShowDownloadWithAudioMP4(t, w, ep(2), "de", "en")
	files, err := os.ReadDir(filepath.Join(w.dl, packName))
	if err != nil || len(files) != 2 {
		t.Fatalf("%v %v", files, err)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', 1), json_object('name', ?, 'size', 1))",
			packName+"/"+files[0].Name(), packName+"/"+files[1].Name())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantGerman(t, w.s)
	if imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	if sl := w.slot(t, 1); sl.FileID == nil || sl.GoodEnough || sl.State != mediafiles.SlotBetterWanted {
		t.Fatalf("English episode %+v", sl)
	}
	if sl := w.slot(t, 2); sl.FileID == nil || !sl.GoodEnough || sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("German episode %+v", sl)
	}
	if ids, why := slotsNotAgain(t, w.s, w.relID); !slices.Equal(ids, []int64{w.slots[1]}) {
		t.Fatalf("not again for %v: %q", ids, why)
	}
}

func TestByHandImportJudgesAudioByTheTracks(t *testing.T) {
	for _, c := range []struct {
		name, track string
		good        bool
	}{
		{"Copper.Valley.S01E02.GERMAN.1080p.WEB.H264-GRP", "en", false},
		{"Copper.Valley.S01E02.1080p.WEB.H264-GRP", "de", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := showSetup(t, nil)
			wantGerman(t, w.s)
			dir := t.TempDir()
			src := filepath.Join(dir, c.name+".mp4")
			data := append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")),
				audioMP4Box("moov", bytes.Join([][]byte{audioMP4Track("vide", "hvc1", "und"), audioMP4Track("soun", "mp4a", c.track)}, nil))...)
			if err := os.WriteFile(src, data, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := (&Importer{Store: w.s, SavePath: dir}).ImportByHand(context.Background(), []ByHandItem{{Path: src, SlotID: w.slots[2]}}, domain.System)
			if err != nil || len(got) != 1 || got[0].Outcome != "placed" {
				t.Fatalf("%+v %v", got, err)
			}
			if sl := w.slot(t, 2); sl.GoodEnough != c.good {
				t.Fatalf("slot %+v, want good enough %v", sl, c.good)
			}
		})
	}
}

// Norwegian tracks say nb or nn where a title says no, Filipino ones fil where
// it says tl: such a movie is in its own language and does not wait in Review.
func TestMovieInItsOwnLanguageIsNotHeld(t *testing.T) {
	for track, original := range map[string]string{"nb": "no", "nn": "no", "no": "no", "fil": "tl"} {
		facts := map[string]any{"audio_languages": []string{track}, "audio_unknown": false, "first_audio_language": track}
		if why := heldWhy(facts, 0, original, nil); why != "" {
			t.Errorf("%s: %s", track, why)
		}
	}
}
