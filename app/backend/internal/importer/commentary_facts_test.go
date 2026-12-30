package importer

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// No stored fact about the film's sound comes from a commentary, however it
// is marked, when the file has the film's own sound too.
func TestFactsPassOverCommentary(t *testing.T) {
	for name, commentary := range map[string]mediafiles.Track{
		"flagged": {Kind: "audio", Format: "truehd", Language: "fr-FR", Channels: 8, Commentary: true},
		"named":   {Kind: "audio", Format: "truehd", Language: "fr-FR", Channels: 8, Name: "Commentaire"},
	} {
		facts := factsOf(mediafiles.Info{Status: "complete", Tracks: []mediafiles.Track{commentary,
			{Kind: "audio", Format: "ac3", Language: "fr-CA", Channels: 6}}})
		mediafiles.SetMainAudio(facts, "fr")
		for key, want := range map[string]any{"audio_codec": "ac3", "audio_channels": "5.1", "french_version": "VFQ", "first_audio_language": "fr"} {
			if facts[key] != want {
				t.Errorf("%s: %s is %v, want %v", name, key, facts[key], want)
			}
		}
	}
	first := factsOf(mediafiles.Info{Tracks: []mediafiles.Track{{Kind: "audio", Language: "ger", Commentary: true}, {Kind: "audio", Language: "eng"}}})
	if first["first_audio_language"] != "en" {
		t.Errorf("first audio language %v, want en", first["first_audio_language"])
	}
	// A rescan clears what a new read no longer says.
	for _, key := range []string{"first_audio_language", "french_version", "name_languages"} {
		if !slices.Contains(HeaderFactKeys, key) {
			t.Errorf("%s is read from the file but never cleared", key)
		}
	}
}

// The import names the French version by the tracks the stored fact uses.
func TestTracksFrenchVersionPassesOverCommentary(t *testing.T) {
	file := fileWithSound(t, fileSound{"fr-CA", "Film", ""}, fileSound{"fr-FR", "Commentaire", ""})
	if got, stored := TracksFrenchVersion(file), InspectFacts(file, "")["french_version"]; got != "VFQ" || stored != got {
		t.Errorf("the import says %q, the stored fact %v, want VFQ", got, stored)
	}
}

// A Release is turned down on its own only on proof. A track in the wanted
// language that is a commentary by its name alone leaves it to a person.
func TestCommentaryNameNeverTurnsDown(t *testing.T) {
	for _, c := range []struct {
		name   string
		second fileSound
		down   bool
	}{
		{"a name alone", fileSound{"en", "English Commentary", ""}, false},
		{"the file's own mark", fileSound{"en", "", "\x01"}, true},
		{"a commentary in another language", fileSound{"fr", "Commentaire", ""}, true},
	} {
		file := fileWithSound(t, fileSound{"de", "Stadium", ""}, c.second)
		facts := InspectFacts(file, "")
		why := copyRefusal(mediafiles.Version{AudioLanguages: []string{"en"}}, "film.mkv", "film", "", facts)
		if why != audioMissingWhy {
			t.Fatalf("%s: refusal %q", c.name, why)
		}
		if got := (fakeRules{wrongAudio: true}).wrongAudioWhy(why, file, facts, []string{"en"}); (got != "") != c.down {
			t.Errorf("%s: turned down with %q, want turned down %v", c.name, got, c.down)
		}
	}
}

// fileSound is one audio track; mark is the body of its commentary flag.
type fileSound struct{ language, name, mark string }

// fileWithSound writes the header of a Matroska video with these audio tracks.
func fileWithSound(t *testing.T, sounds ...fileSound) string {
	t.Helper()
	el := func(id, body string) string {
		return id + string([]byte{0x40 | byte(len(body)>>8), byte(len(body))}) + body
	}
	tracks := el("\xae", el("\x83", "\x01")+el("\x86", "V_MPEGH/ISO/HEVC"))
	for _, s := range sounds {
		tracks += el("\xae", el("\x83", "\x02")+el("\x86", "A_AC3")+el("\x22\xb5\x9d", s.language)+el("\x53\x6e", s.name)+el("\x55\xaf", s.mark))
	}
	file := filepath.Join(t.TempDir(), "film.mkv")
	if err := os.WriteFile(file, []byte(el("\x1a\x45\xdf\xa3", el("\x42\x82", "matroska"))+el("\x18\x53\x80\x67", el("\x16\x54\xae\x6b", tracks))), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}
