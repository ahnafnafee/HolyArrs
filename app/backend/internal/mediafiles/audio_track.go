package mediafiles

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// SetMainAudio makes the audio_codec and audio_channels facts of a video the
// ones of its main audio track, so the file name, the stats, the arr API and
// the quality check all describe the same track. original is the title's
// original language, "" when not known. Facts with no audio track list are
// left as they are.
func SetMainAudio(info map[string]any, original string) {
	t, ok := mainAudioTrack(audioTrackFacts(info["audio_track_list"]), original)
	if !ok {
		return
	}
	info["audio_codec"] = t.codec
	if t.channels == "" {
		delete(info, "audio_channels")
	} else {
		info["audio_channels"] = t.channels
	}
}

// mainAudioTrack picks a video's main audio track. Commentaries and
// descriptions never are, unless the file has nothing else. Of the others, a
// track in the title's original language comes first when one is, as that is
// the film's own sound; then the best codec on the release name scale, then
// the most channels, then file order. false when no track has a known codec.
func mainAudioTrack(tracks []audioTrackFact, original string) (audioTrackFact, bool) {
	tracks = slices.DeleteFunc(tracks, func(t audioTrackFact) bool { return t.codec == "" })
	if len(tracks) == 0 {
		return audioTrackFact{}, false
	}
	only := func(keep func(audioTrackFact) bool) bool {
		var kept []audioTrackFact
		for _, t := range tracks {
			if keep(t) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			return false
		}
		tracks = kept
		return true
	}
	if !only(func(t audioTrackFact) bool { return !t.extra }) {
		return tracks[0], true
	}
	if original != "" {
		only(func(t audioTrackFact) bool { return SameLanguage(t.language, original) })
	}
	best := tracks[0]
	for _, t := range tracks[1:] {
		if r, b := trackRank(t.codec), trackRank(best.codec); r > b || r == b && channelCount(t.channels) > channelCount(best.channels) {
			best = t
		}
	}
	return best, true
}

// trackRank is AudioRank for a codec read from a file. The header calls every
// DTS kind "dts", so it ranks as DTS-HD MA: a stereo FLAC or PCM track next
// to a 5.1 DTS-HD one is not the main track. Release names never list ALAC,
// which is lossless like FLAC.
func trackRank(codec string) int {
	switch codec {
	case "dts":
		codec = "dts_hd_ma"
	case "alac":
		codec = "flac"
	}
	return releasename.AudioRank(codec)
}

// audioTrackFact is one entry of the stored audio track list.
type audioTrackFact struct {
	codec, channels, language string
	extra                     bool
}

// audioTrackFacts reads the audio track list as an import holds it and as
// it reads back from the database.
func audioTrackFacts(v any) []audioTrackFact {
	var entries []map[string]any
	switch l := v.(type) {
	case []map[string]any:
		entries = l
	case []any:
		for _, e := range l {
			if m, ok := e.(map[string]any); ok {
				entries = append(entries, m)
			}
		}
	}
	out := make([]audioTrackFact, 0, len(entries))
	for _, m := range entries {
		var t audioTrackFact
		t.codec, _ = m["codec"].(string)
		t.channels, _ = m["channels"].(string)
		t.language, _ = m["language"].(string)
		t.extra, _ = m["extra"].(bool)
		out = append(out, t)
	}
	return out
}

// speakers counts the channels in words such as 5.1 (6) or 2.0 (2).
func speakers(words string) int {
	front, low, _ := strings.Cut(words, ".")
	a, _ := strconv.Atoi(front)
	b, _ := strconv.Atoi(low)
	return a + b
}

// channelCount orders channel words such as 7.1 and 2.0; 0 when not known.
func channelCount(words string) float64 {
	n, _ := strconv.ParseFloat(words, 64)
	return n
}

// commentaryWord is the word for a commentary in the languages we know it in.
const commentaryWord = `(commentar(y|ies)|kommentar|commentaire|commentaar|coment[aá]rio|comment[oi]\b)`

// commentaryName finds a commentary by its track's name, and notCommentary a
// name that says the track has none, such as "Without Director's Commentary".
var (
	commentaryName = regexp.MustCompile(commentaryWord)
	notCommentary  = regexp.MustCompile(`\b(no|non|without|ohne|sans|sin|sem|senza)[ -]((director['’]?s?|audio) )?` + commentaryWord)
)

// extraWords mark a description for the blind or a music-only track in a
// track's name.
var extraWords = []string{"description", "descriptive", "deskription", "isolated score"}

// commentary says an audio track is a commentary, by the file's own mark or
// by its name.
func commentary(t Track) bool {
	n := strings.ToLower(t.Name)
	return t.Commentary || commentaryName.MatchString(n) && !notCommentary.MatchString(n)
}

// ExtraAudio says an audio track is a commentary, a description for the
// blind or the music alone: none is the film's own sound.
func ExtraAudio(t Track) bool {
	n := strings.ToLower(t.Name)
	return commentary(t) || slices.ContainsFunc(extraWords, func(w string) bool { return strings.Contains(n, w) })
}

// FilmAudio is the audio tracks that say which languages a video is in: all
// but its commentaries, or all of them when it has nothing else. The file's own
// mark is proof; a name alone is not: on a match, "English Commentary" next to
// the stadium's sound is the main one. So a track only named so counts until
// another one names a language.
func FilmAudio(tracks []Track) []Track {
	var all, unmarked, film []Track
	known := false
	for _, t := range tracks {
		if t.Kind != "audio" {
			continue
		}
		all = append(all, t)
		if t.Commentary {
			continue
		}
		unmarked = append(unmarked, t)
		if !commentary(t) {
			film = append(film, t)
			_, ok := normalizeLanguage(t.Language)
			known = known || ok && !t.Untagged
		}
	}
	switch {
	case known:
		return film
	case len(unmarked) > 0:
		return unmarked
	}
	return all
}
