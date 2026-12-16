package importer

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func turnDownWrongAudio(t *testing.T, s *database.Store) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		return database.PutSetting(tx, "what_to_pick", "turn_down_wrong_audio", "true", domain.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
}

// #1253: with the setting on, tagged audio that lacks the Version's language
// turns the Release down for that Slot and asks for another search. A track
// with no language still waits for a person.
func TestWrongAudio_Movie(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264.MULTI-HOLYARRS"
	for _, c := range []struct {
		name   string
		tracks []string
		down   bool
	}{
		{"another language", []string{"ja"}, true},
		{"chosen by hand", []string{"ja"}, false},
		{"an untagged track too", []string{"ja", ""}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, releaseID, _ := upgradeWorld(t, base, base, "")
			replaceDownloadWithAudioMP4(t, w, base, c.tracks...)
			setVersionAudio(t, w, "en")
			turnDownWrongAudio(t, w.s)
			if c.name == "chosen by hand" {
				if err := w.s.AddEvent(context.Background(), &domain.Event{Actor: domain.System, Kind: "release_chosen_by_hand", Summary: "Chosen by hand",
					Data: map[string]any{"release_id": releaseID}}); err != nil {
					t.Fatal(err)
				}
			}
			var again []int64
			var removed int
			im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) },
				OnDownloadRejected: func(context.Context, int64) { removed++ }}
			if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			var rel domain.Release
			if err := database.Get(context.Background(), w.s.Read(), "releases", releaseID, &rel); err != nil {
				t.Fatal(err)
			}
			state := slotOf(t, w).State
			if !c.down {
				if state != mediafiles.SlotNeedsADecision || rel.State == "turned_down" || len(again) != 0 || removed != 0 {
					t.Fatalf("slot %s release %s again %v removed %d", state, rel.State, again, removed)
				}
				return
			}
			ids, _ := rel.Verdict["turned_down_slot_ids"].([]any)
			why, _ := rel.Verdict["turned_down_reason"].(string)
			if state != mediafiles.SlotRejected || rel.State != "turned_down" || len(ids) != 1 || why != "wrong audio language: the file has ja; this Version asks for en" ||
				len(again) != 1 || removed != 1 {
				t.Fatalf("slot %s release %s %v again %v removed %d", state, rel.State, rel.Verdict, again, removed)
			}
		})
	}
}

func TestWrongAudio_Episode(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	replaceShowDownloadWithAudioMP4(t, w, ep(1), "ja")
	setShowVersionAudio(t, w, "en")
	turnDownWrongAudio(t, w.s)
	var again []int64
	im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if slot := w.slot(t, 1); imp.State != "rejected" || slot.State != mediafiles.SlotRejected || len(again) != 1 {
		t.Fatalf("import %s slot %s again %v", imp.State, slot.State, again)
	}
}

// An upgrade with the wrong audio leaves the copy in place untouched.
func TestWrongAudio_UpgradeKeepsTheCopy(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264.MULTI-HOLYARRS"
	w, _, oldID := upgradeWorld(t, base, base, "Dune.Part.Two.2024.720p.WEB.H264-HOLYARRS")
	replaceDownloadWithAudioMP4(t, w, base, "ja")
	setVersionAudio(t, w, "en")
	turnDownWrongAudio(t, w.s)
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	var old mediafiles.File
	if err := database.Get(context.Background(), w.s.Read(), "files", oldID, &old); err != nil {
		t.Fatal(err)
	}
	if sl := slotOf(t, w); old.State != "present" || sl.FileID == nil || *sl.FileID != oldID ||
		sl.State != mediafiles.SlotInLibrary && sl.State != mediafiles.SlotBetterWanted {
		t.Fatalf("file %s slot %+v", old.State, sl)
	}
}

// A person who runs the import again from Review decides; nothing is turned down.
func TestWrongAudio_PersonRetryStaysInReview(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264.MULTI-HOLYARRS"
	w, releaseID, _ := upgradeWorld(t, base, base, "")
	replaceDownloadWithAudioMP4(t, w, base, "ja")
	setVersionAudio(t, w, "en")
	turnDownWrongAudio(t, w.s)
	removed := 0
	im := &Importer{Store: w.s, OnDownloadRejected: func(context.Context, int64) { removed++ }}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.Actor{Kind: "user", ID: 1}); err != nil {
		t.Fatal(err)
	}
	var rel domain.Release
	if err := database.Get(context.Background(), w.s.Read(), "releases", releaseID, &rel); err != nil {
		t.Fatal(err)
	}
	if st := slotOf(t, w).State; st != mediafiles.SlotNeedsADecision || rel.State == "turned_down" || removed != 0 {
		t.Fatalf("slot %s release %s removed %d", st, rel.State, removed)
	}
}
