package mediafiles

import (
	"bytes"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// mkvSound is one audio track; no language leaves the track untagged.
func mkvSound(number uint64, language, name string, flagged bool) []byte {
	parts := [][]byte{mkvStr(ebmlNameID, name), mkvEl(ebmlAudioID, mkvUint(ebmlChannelsID, 2))}
	if language != "" {
		parts = append(parts, mkvStr(ebmlLanguageID, language))
	}
	if flagged {
		parts = append(parts, mkvUint(ebmlFlagCommentary, 1))
	}
	return mkvEntry(2, number, "A_AC3", parts...)
}

// A commentary never gives a film its languages, and no real language is lost
// to a name that only looks like one.
func TestCommentaryLanguages(t *testing.T) {
	type sound struct {
		language, name string
		flagged        bool
	}
	for _, c := range []struct {
		name    string
		sounds  []sound
		want    []string
		unknown bool
	}{
		{"named, after the film", []sound{{"eng", "", false}, {"ger", "Director's Commentary", false}}, []string{"en"}, false},
		{"named, before the film", []sound{{"ger", "Commentary by the cast", false}, {"eng", "Surround 5.1", false}}, []string{"en"}, false},
		{"flagged, no name", []sound{{"eng", "", false}, {"ger", "", true}}, []string{"en"}, false},
		{"flagged, the film names no language", []sound{{"und", "", false}, {"ger", "", true}}, nil, true},
		{"flagged, the film is untagged", []sound{{"", "", false}, {"ger", "", true}}, nil, false},
		{"German", []sound{{"eng", "", false}, {"ger", "Audiokommentar", false}}, []string{"en"}, false},
		{"French", []sound{{"eng", "", false}, {"fre", "Commentaire du réalisateur", false}}, []string{"en"}, false},
		{"Spanish", []sound{{"eng", "", false}, {"spa", "Comentarios del director", false}}, []string{"en"}, false},
		{"Portuguese", []sound{{"eng", "", false}, {"por", "Comentário", false}}, []string{"en"}, false},
		{"Italian", []sound{{"eng", "", false}, {"ita", "Commento del regista", false}}, []string{"en"}, false},
		{"Dutch", []sound{{"eng", "", false}, {"dut", "Commentaar", false}}, []string{"en"}, false},
		{"several speakers", []sound{{"eng", "", false}, {"ger", "Commentaries", false}}, []string{"en"}, false},
		{"in the film's own language", []sound{{"eng", "", false}, {"eng", "Commentary", false}}, []string{"en"}, false},
		{"only commentaries", []sound{{"eng", "Commentary", false}, {"ger", "", true}}, []string{"en"}, false},
		{"one flagged commentary alone", []sound{{"eng", "", true}}, []string{"en"}, false},
		{"sports, the stadium has no language", []sound{{"eng", "English Commentary", false}, {"und", "Stadium Sound", false}}, []string{"en"}, true},
		{"sports, the stadium is untagged", []sound{{"spa", "Spanish Commentary", false}, {"", "Stadium Sound", false}}, []string{"es"}, false},
		{"no commentary", []sound{{"eng", "No Commentary", false}, {"fre", "", false}}, []string{"en", "fr"}, false},
		{"without the director's commentary", []sound{{"eng", "Without Director's Commentary", false}, {"fre", "", false}}, []string{"en", "fr"}, false},
		{"another language's commentary", []sound{{"eng", "", false}, {"ger", "Non-English Commentary", false}}, []string{"en"}, false},
		{"no director's commentary, curly", []sound{{"eng", "No Director’s Commentary", false}, {"fre", "", false}}, []string{"en", "fr"}, false},
		{"no audio commentary", []sound{{"eng", "No Audio Commentary", false}, {"fre", "", false}}, []string{"en", "fr"}, false},
		{"ohne Kommentar", []sound{{"ger", "Ohne Kommentar", false}, {"eng", "", false}}, []string{"de", "en"}, false},
		{"a word that ends in no", []sound{{"eng", "", false}, {"ger", "Casino Commentary", false}}, []string{"en"}, false},
		{"a description is in the film's language", []sound{{"fre", "", false}, {"eng", "Audio Description", false}}, []string{"en", "fr"}, false},
	} {
		tracks := [][]byte{mkvEntry(1, 1, "V_MPEGH/ISO/HEVC")}
		for i, s := range c.sounds {
			tracks = append(tracks, mkvSound(uint64(i+2), s.language, s.name, s.flagged))
		}
		got := inspectBytes(t, mkvMovie(mkvEl(ebmlTracksID, tracks...)))
		if !slices.Equal(got.AudioLanguages, c.want) || got.AudioUnknown != c.unknown {
			t.Errorf("%s: languages %v unknown %v, want %v %v", c.name, got.AudioLanguages, got.AudioUnknown, c.want, c.unknown)
		}
		if got.AudioTracks != len(c.sounds) {
			t.Errorf("%s: %d audio tracks, the file holds %d", c.name, got.AudioTracks, len(c.sounds))
		}
	}
}

// An MP4 marks a commentary with a role or the track's title, both in the
// track's user data; user data that makes no sense is passed over.
func TestCommentaryInMP4(t *testing.T) {
	sound := func(id uint32, language, handler string, udta ...[]byte) []byte {
		track := trak(tkhd(id, true, 0, 0), 48000, "soun", language, handler, audioEntry("ac-3", 2))
		return bx("trak", track[8:], bx("udta", udta...))
	}
	kind := func(scheme, role string) []byte { return bx("kind", u32(0), []byte(scheme+"\x00"+role+"\x00")) }
	const dash = "urn:mpeg:dash:role:2011"
	video := trak(tkhd(1, true, 1920, 1080), 24000, "vide", "und", "", visualEntry("hvc1", 1920, 1080))
	for _, c := range []struct {
		name  string
		extra []byte
		want  []string
	}{
		{"thousands of empty parts", bytes.Repeat(bx("free"), maxHeaderElements), []string{"de", "en"}},
		{"role", kind(dash, "commentary"), []string{"en"}},
		{"title", bx("name", []byte("Director's Commentary")), []string{"en"}},
		{"another role", kind(dash, "dub"), []string{"de", "en"}},
		{"another scheme", kind("urn:example", "commentary"), []string{"de", "en"}},
		{"role cut short", bx("kind", u32(0), []byte(dash)), []string{"de", "en"}},
		{"empty role", bx("kind"), []string{"de", "en"}},
		{"QuickTime's closing zeros", make([]byte, 4), []string{"de", "en"}},
		{"a size past the end", []byte("\x7f\xff\xff\xffkind"), []string{"de", "en"}},
	} {
		got := inspectBytes(t, mp4File(mvhd(1000, 5000), video, sound(2, "eng", "SoundHandler"), sound(3, "ger", "SoundHandler", c.extra)))
		if !slices.Equal(got.AudioLanguages, c.want) || got.AudioTracks != 2 {
			t.Errorf("%s: languages %v tracks %d, want %v", c.name, got.AudioLanguages, got.AudioTracks, c.want)
		}
	}
	// A plain title does not hide what the handler says of the track.
	got := inspectBytes(t, mp4File(mvhd(1000, 5000), video, sound(2, "eng", ""), sound(3, "ger", "Director's Commentary", bx("name", []byte("Stereo")))))
	if !slices.Equal(got.AudioLanguages, []string{"en"}) {
		t.Errorf("handler: languages %v, want [en]", got.AudioLanguages)
	}
	got = inspectBytes(t, mp4File(mvhd(1000, 5000), video, sound(2, "eng", "Audio Description", bx("name", []byte("English"))), sound(3, "fre", "VFQ", bx("name", []byte("French")))))
	if !ExtraAudio(got.Tracks[1]) || releasename.FrenchVersionOfTrack(got.Tracks[2].Language, got.Tracks[2].Name) != "VFQ" {
		t.Errorf("handler hidden by the title: %q, %q", got.Tracks[1].Name, got.Tracks[2].Name)
	}
}
