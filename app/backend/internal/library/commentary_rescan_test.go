package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Library rescan reads files stored before commentaries were passed over
// again. One that only had the wanted language as a commentary becomes wanted
// in a better copy and stays on disk; every other file keeps its state.
func TestRescanPassesOverCommentary(t *testing.T) {
	film := []mkvAudio{{codec: "A_AC3", language: "eng", channels: 6}, {codec: "A_AC3", language: "ger", channels: 2, name: "Audiokommentar"}}
	french := []mkvAudio{{codec: "A_AC3", language: "fre", channels: 6}, {codec: "A_AC3", language: "ger", channels: 2, name: "Commentaire"}}
	match := []mkvAudio{{codec: "A_AC3", language: "eng", channels: 2, name: "English Commentary"}, {codec: "A_AC3", language: "und", channels: 2, name: "Stadium Sound"}}
	for _, c := range []struct {
		name, wanted string
		tracks       []mkvAudio
		stored       string
		good         bool
	}{
		{"the wanted language is only a commentary", "de", film, "en", false},
		{"the film is in the wanted language", "en", film, "en", true},
		{"sports with a commentator", "en", match, "en", true},
		{"a French film", "fr", french, "fr", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, ctx := open(t), context.Background()
			lf := addFolder(t, s)
			folder := "Dune - Part Two (2024)"
			rel := folder + "/Dune.Part.Two.2024.1080p.WEB-DL.H.264-GRP.mkv"
			full := filepath.Join(lf.Path, filepath.FromSlash(rel))
			writeFile(t, full, mkvWithAudio(c.tracks...))
			id, err := AddMovie(ctx, s, dune, AddOptions{PickRulesID: languageRules(t, s, "One language", []string{c.wanted}), Adopt: &Adoption{FolderName: folder, File: rel, Size: 4 << 30}}, nil, now, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			asBefore(t, s)
			if err := s.Write(ctx, func(tx *sql.Tx) error { // as 1.4.16 stored it
				if _, err := tx.Exec("UPDATE versions SET audio_languages = json_array(?)", c.wanted); err != nil {
					return err
				}
				_, err := tx.Exec(`UPDATE files SET media_info = json_set(media_info, '$.audio_languages', json('["de","en","fr"]'), '$.facts_version', 8,
					'$.first_audio_language', 'de', '$.french_version', 'VFF', '$.name_languages', json('["de"]'))`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := (&Service{Store: s}).Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			wantSlot(t, s, id, c.good)
			info := fileRow(t, s, *slotsOf(t, s, id)[0].FileID).MediaInfo
			if fmt.Sprint(info["audio_languages"]) != "["+c.stored+"]" || info["first_audio_language"] != c.stored || info["french_version"] != nil {
				t.Errorf("old facts stay: languages %v, first %v, French version %v", info["audio_languages"], info["first_audio_language"], info["french_version"])
			}
			if _, err := os.Stat(full); err != nil {
				t.Errorf("the file must stay: %v", err)
			}
		})
	}
}
