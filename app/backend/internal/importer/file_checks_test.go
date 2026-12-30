package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Files held for Review before import: play length, video track, first audio.
func TestHeldWhy(t *testing.T) {
	f := func(kv ...any) map[string]any {
		m := map[string]any{"container": "matroska", "video_tracks": 1}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	cases := []struct {
		name     string
		facts    map[string]any
		minutes  int
		original string
		wanted   []string
		held     bool
	}{
		{"right length", f("runtime_seconds", 96*60), 96, "en", nil, false},
		{"half length fake (tydude repro)", f("runtime_seconds", 2880), 96, "en", nil, true},
		{"99 min as a 110 min film: inside 15%", f("runtime_seconds", 99*60), 110, "en", nil, false},
		{"99 min Russian film as The Book Thief (131 min)", f("runtime_seconds", 99*60), 131, "en", nil, true},
		{"short film, 12 min floor", f("runtime_seconds", 30*60), 40, "en", nil, false},
		{"Talk to Me matched to a 21 min short", f("runtime_seconds", 95*60), 21, "en", nil, true},
		{"Title under 20 min: skipped", f("runtime_seconds", 95*60), 15, "en", nil, false},
		{"long extended cut (+45%)", f("runtime_seconds", 145*60), 100, "en", nil, false},
		{"too long", f("runtime_seconds", 180*60), 100, "en", nil, true},
		{"extended cut 20 min longer", f("runtime_seconds", 120*60), 100, "en", nil, false},
		{"runtime unknown", f(), 96, "en", nil, false},
		{"title runtime unknown", f("runtime_seconds", 2880), 0, "en", nil, false},
		{"no video track", f("video_tracks", 0, "runtime_seconds", 96*60), 96, "en", nil, true},
		{"unreadable container: no verdict", map[string]any{"video_tracks": 0}, 96, "en", nil, false},
		{"no audio track (#3089)", f("container", "mp4", "inspection_status", "complete", "audio_tracks", 0), 96, "en", nil, true},
		{"no audio track seen in a partial read", f("container", "mp4", "inspection_status", "partial", "audio_tracks", 0), 96, "en", nil, false},
		{"no audio track seen in a TS, whose reader can miss one", f("container", "mpegts", "inspection_status", "complete", "audio_tracks", 0), 96, "en", nil, false},
		{"Korean audio first on an English film", f("runtime_seconds", 125*60, "first_audio_language", "ko"), 124, "en", nil, true},
		{"original language first", f("runtime_seconds", 125*60, "first_audio_language", "ko"), 124, "ko", nil, false},
		{"wanted dub first", f("runtime_seconds", 125*60, "first_audio_language", "de"), 124, "en", []string{"de"}, false},
		{"Italian first, English second on an English film (#1314)", f("first_audio_language", "it", "audio_languages", []string{"it", "en"}), 124, "en", nil, false},
		{"Italian only on an English film (#1314)", f("first_audio_language", "it", "audio_languages", []string{"it"}), 124, "en", nil, true},
		{"Italian and French, no English (#1314)", f("first_audio_language", "it", "audio_languages", []string{"it", "fr"}), 124, "en", nil, true},
		{"wanted dub on the second track (#1314)", f("first_audio_language", "it", "audio_languages", []any{"de", "it"}), 124, "en", []string{"de"}, false},
		{"stored facts ([]any) with English second (#1314)", f("first_audio_language", "it", "audio_languages", []any{"en", "it"}), 124, "en", nil, false},
		{"no track list at all keeps the old hold (#1314)", f("first_audio_language", "it"), 124, "en", nil, true},
		{"untagged first audio", f("runtime_seconds", 125*60), 124, "en", nil, false},
		{"title language unknown", f("first_audio_language", "ko"), 124, "", nil, false},
		{"Chinese audio on a Cantonese film (#1675)", f("first_audio_language", "zh"), 124, "cn", nil, false},
		{"Cantonese audio on a Cantonese film (#1675)", f("first_audio_language", "yue"), 124, "cn", nil, false},
		{"Cantonese audio, Chinese wanted (#1675)", f("first_audio_language", "yue"), 124, "en", []string{"zh"}, false},
		{"English audio only on a Cantonese film (#1675)", f("first_audio_language", "en"), 124, "cn", nil, true},
	}
	for _, c := range cases {
		if got := heldWhy(c.facts, c.minutes, c.original, c.wanted); (got != "") != c.held {
			t.Errorf("%s: heldWhy = %q, held want %v", c.name, got, c.held)
		}
	}
}

// LengthOff judges a file already in the Library by the same limits as a
// download, whatever shape the stored play length has (#1968).
func TestLengthOff(t *testing.T) {
	for _, c := range []struct {
		name    string
		facts   map[string]any
		minutes int
		off     bool
	}{
		{"Henry Sugar: 86 min file, 39 min listing", map[string]any{"runtime_seconds": float64(86 * 60)}, 39, true},
		{"read back from the database as float64, close", map[string]any{"runtime_seconds": float64(100 * 60)}, 100, false},
		{"exactly 15 min short of 100", map[string]any{"runtime_seconds": 85 * 60}, 100, false},
		{"one second shorter", map[string]any{"runtime_seconds": 85*60 - 1}, 100, true},
		{"exactly 50 min long on 100", map[string]any{"runtime_seconds": 150 * 60}, 100, false},
		{"one second longer", map[string]any{"runtime_seconds": 150*60 + 1}, 100, true},
		{"a sample", map[string]any{"runtime_seconds": 60}, 100, true},
		{"not inspected", map[string]any{}, 100, false},
		{"nil facts", nil, 100, false},
		{"text, not a number", map[string]any{"runtime_seconds": "5160"}, 100, false},
		{"negative", map[string]any{"runtime_seconds": -5}, 100, false},
		{"runtime unknown", map[string]any{"runtime_seconds": 5160}, 0, false},
		{"short film under 20 min", map[string]any{"runtime_seconds": 5160}, 19, false},
	} {
		if got := LengthOff(c.facts, c.minutes); (got != "") != c.off {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	if got := LengthOff(map[string]any{"runtime_seconds": 5160}, 39); got != "it plays 86 min but the title runs 39 min; check it is the right one" {
		t.Errorf("message changed, the translations key on it: %q", got)
	}
}

// What a movie's name promises decides whether a file without the title's
// language is held, through a whole import (#2161).
func TestImportHoldsOneLanguageFile(t *testing.T) {
	const pre = "Dune.Part.Two.2024."
	for _, c := range []struct {
		what, name string
		tracks     []string
		held       bool
		version    string
	}{
		{"picked by hand, knowing", pre + "POLISH.1080p.WEB.H264-GRP", []string{"pl"}, false, ""},
		{"Multi-Subs is not audio", pre + "POLISH.MULTi-Subs.1080p.WEB.H264-GRP", []string{"pl"}, false, ""},
		{"MULTi with one language", pre + "POLISH.MULTi.1080p.WEB.H264-GRP", []string{"pl"}, true, ""},
		{"dual with one language", pre + "POLISH.DUAL.1080p.WEB.H264-GRP", []string{"pl"}, true, ""},
		{"German DL without the original", pre + "German.DL.1080p.WEB.H264-GRP", []string{"de"}, true, ""},
		{"no language in the name", pre + "1080p.WEB.H264-GRP", []string{"pl"}, true, ""},
		{"MULTi that kept its promise", pre + "POLISH.MULTi.1080p.WEB.H264-GRP", []string{"pl", "en"}, false, ""},
		{"German DL with an untagged track", pre + "German.DL.1080p.WEB.H264-GRP", []string{"de", ""}, false, ""},
		{"a French Version's French file", pre + "MULTi.VFF.1080p.WEB.H264-GRP", []string{"fr"}, false, `["fr"]`},
	} {
		t.Run(c.what, func(t *testing.T) {
			w := setup(t)
			ctx := context.Background()
			data, err := os.ReadFile(mkvFile(t, c.name+".mkv", c.tracks...))
			if err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(w.dl, relName+".mkv"))
			if err := os.WriteFile(filepath.Join(w.dl, c.name+".mkv"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			seen := `[{"name":"` + c.name + `.mkv","size":` + strconv.Itoa(len(data)) + `}]`
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE titles SET original_language = 'en'"); err != nil {
					return err
				}
				if c.version != "" {
					if _, err := tx.Exec("UPDATE versions SET audio_languages = ?", c.version); err != nil {
						return err
					}
				}
				_, err := tx.Exec("UPDATE downloads SET files_seen = ?", seen)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			why := ""
			if len(imp.Plan) == 1 {
				why = strings.Join(imp.Plan[0].Why, "; ")
			}
			if held := strings.Contains(why, "the first audio track is"); held != c.held || (imp.State == "done") == c.held {
				t.Errorf("state %s, why %q, want held %v", imp.State, why, c.held)
			}
		})
	}
}
