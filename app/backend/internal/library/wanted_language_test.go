package library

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

// languageRules makes Pick rules that want these languages only.
func languageRules(t *testing.T, s *database.Store, name string, wanted []string) int64 {
	t.Helper()
	in := PickRulesInput{Name: name, Kinds: []string{"movie"}, Body: mediafiles.GoodEveryday()}
	in.Body.Language = mediafiles.LanguageRule{Wanted: wanted}
	p, err := CreatePickRules(context.Background(), s, in, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

// frenchDune adds the movie with its file on disk, whose one track is French.
func frenchDune(t *testing.T, s *database.Store, lf mediafiles.LibraryFolder, rules int64) int64 {
	t.Helper()
	folder := "Dune - Part Two (2024)"
	rel := folder + "/Dune.Part.Two.2024.1080p.WEB-DL.H.264-GRP.mkv"
	writeInspectionMP4(t, filepath.Join(lf.Path, filepath.FromSlash(rel)))
	id, err := AddMovie(context.Background(), s, dune, AddOptions{PickRulesID: rules, Adopt: &Adoption{FolderName: folder, File: rel, Size: 4 << 30}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func wantSlot(t *testing.T, s *database.Store, titleID int64, good bool) {
	t.Helper()
	want := mediafiles.SlotInLibrary
	if !good {
		want = mediafiles.SlotBetterWanted
	}
	if sl := slotsOf(t, s, titleID)[0]; sl.FileID == nil || sl.State != want || sl.GoodEnough != good {
		t.Fatalf("slot %+v, want %s", sl, want)
	}
}

func TestAdoptedFileIsJudgedByItsTracks(t *testing.T) {
	for wanted, good := range map[string]bool{"fr": true, "de": false} {
		t.Run(wanted, func(t *testing.T) {
			s := open(t)
			id := frenchDune(t, s, addFolder(t, s), languageRules(t, s, "One language", []string{wanted}))
			wantSlot(t, s, id, good)
		})
	}
}

// A Version that names its audio languages is asked for those, not for the
// languages of its Pick rules.
func TestVersionLanguagesComeBeforeTheRules(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	rules := languageRules(t, s, "English", []string{"en"})
	id := frenchDune(t, s, addFolder(t, s), rules)
	wantSlot(t, s, id, false)
	for _, c := range []struct {
		audio string
		good  bool
	}{{`["fr"]`, true}, {`["fr","en"]`, false}, {`[]`, false}} {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE versions SET audio_languages = ?", c.audio)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := RecheckPickRules(ctx, s, rules, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, s, id, c.good)
	}
}

// asBefore puts the movie's Slot back to what 1.4.12 stored for any file of
// that quality.
func asBefore(t *testing.T, s *database.Store) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', good_enough = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// The update that made files answer to the wanted languages judges them once
// again; rules that take any language are left alone.
func TestWantedLanguageIsRecheckedOnce(t *testing.T) {
	for _, c := range []struct {
		name    string
		wanted  []string
		version string
		good    bool
	}{
		{"German", []string{"de"}, `[]`, false},
		{"any language", mediafiles.PickLanguages(), `[]`, true},
		{"any language, a German Version", mediafiles.PickLanguages(), `["de"]`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			id := frenchDune(t, s, addFolder(t, s), languageRules(t, s, c.name, c.wanted))
			asBefore(t, s)
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE versions SET audio_languages = ?", c.version)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			svc, _, _ := runQueue(t, s, nil)
			if err := svc.QueueRecheckWantedLanguage(ctx); err != nil {
				t.Fatal(err)
			}
			js, err := database.Select[domain.Job](ctx, s.Read(), "jobs", "kind = ?", KindRecheckPickRules)
			if err != nil || len(js) != 1 || time.Until(js[0].RunAfter) < time.Minute {
				t.Fatalf("want one job, some minutes after the start: %+v %v", js, err)
			}
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE jobs SET run_after = '2020-01-01T00:00:00Z'")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if js = waitJobs(t, s, 1); js[0].State != "done" {
				t.Fatalf("job %+v", js[0])
			}
			wantSlot(t, s, id, c.good)
			if err := svc.QueueRecheckWantedLanguage(ctx); err != nil {
				t.Fatal(err)
			}
			if js = waitJobs(t, s, 1); len(js) != 1 {
				t.Fatalf("asked for a second time: %+v", js)
			}
		})
	}
}

// A file whose tracks were not read properly is left alone, until a rescan or
// a check reads them.
func TestFileReadLaterIsJudgedByItsTracks(t *testing.T) {
	for _, c := range []struct {
		name   string
		wanted []string
		good   bool
	}{{"German", []string{"de"}, false}, {"French", []string{"fr"}, true}, {"any language", mediafiles.PickLanguages(), true}} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			rules := languageRules(t, s, c.name, c.wanted)
			id := frenchDune(t, s, addFolder(t, s), rules)
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE files SET media_info = json_set(media_info, '$.audio_languages', json('[]'), '$.audio_unknown', json('true'))`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			asBefore(t, s)
			if _, err := RecheckPickRules(ctx, s, rules, domain.System); err != nil {
				t.Fatal(err)
			}
			wantSlot(t, s, id, true)
			if got, err := (&Service{Store: s}).CheckFiles(ctx, []int64{*slotsOf(t, s, id)[0].FileID}, domain.System); err != nil || len(got) != 1 {
				t.Fatalf("%+v %v", got, err)
			}
			wantSlot(t, s, id, c.good)
		})
	}
}

// Facts from before the first track's own language was kept cannot tell a tagged
// English track from one without a language; the read that can judges the file.
func TestFirstTrackReadLaterIsJudged(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	id := frenchDune(t, s, addFolder(t, s), languageRules(t, s, "Japanese", []string{"ja"}))
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE titles SET original_language = 'ja'"); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE files SET media_info = json('{"audio_languages":["en"],"audio_unknown":false}')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	asBefore(t, s)
	info := map[string]any{"audio_languages": []string{"en"}, "audio_unknown": false}
	svc := &Service{Store: s}
	for _, good := range []bool{true, false} {
		if !good {
			info["first_audio_language"] = "en"
		}
		if err := svc.updateFileInspection(ctx, *slotsOf(t, s, id)[0].FileID, info, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, s, id, good)
	}
}
