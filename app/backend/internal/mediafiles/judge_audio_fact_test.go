package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A file named without its audio is judged by the audio codec its first
// track carries, so the audio traits see it.
func TestJudgeNameReadsInspectedAudio(t *testing.T) {
	name := "Film (2000) Remux-2160p.mkv"
	cases := []struct {
		codec  string
		trait  string
		want   bool
		format string
	}{
		{"truehd", "truehd_audio", true, "truehd"},
		{"dts", "dts_audio", true, "dts"},
		{"eac3", "truehd_audio", false, "eac3"},
		{"", "truehd_audio", false, ""},
	}
	for _, c := range cases {
		mi := map[string]any{"video_codec": "hevc"}
		if c.codec != "" {
			mi["audio_codec"] = c.codec
		}
		p := releasename.Parse(JudgeName(name, mi), releasename.Hints{})
		if p.Audio.Format != c.format {
			t.Errorf("codec %q: format %q, want %q", c.codec, p.Audio.Format, c.format)
		}
		if got, _ := traitMatches(c.trait, p); got != c.want {
			t.Errorf("codec %q: %s = %v, want %v", c.codec, c.trait, got, c.want)
		}
	}
	// The name wins when it already names its audio. The inspected codec
	// ranks above the named one, so a name that is not left alone would
	// read as TrueHD.
	mi := map[string]any{"video_codec": "hevc", "audio_codec": "truehd"}
	p := releasename.Parse(JudgeName("Film.2000.2160p.BluRay.AC3.x265-GRP", mi), releasename.Hints{})
	if p.Audio.Format != "ac3" {
		t.Errorf("named AC3: got %q, want ac3", p.Audio.Format)
	}
}

// The added audio word never costs the name its release group, whether or
// not the parser counts that word as a tag.
func TestJudgeNameAudioKeepsGroup(t *testing.T) {
	for _, codec := range []string{"truehd", "dts", "alac", "vorbis", "pcm", "mp2"} {
		mi := map[string]any{"video_codec": "hevc", "audio_codec": codec}
		p := releasename.Parse(JudgeName("Film.2000.2160p.BluRay.x265-GRP", mi), releasename.Hints{})
		if p.Group.Value != "GRP" {
			t.Errorf("codec %q: group %q, want GRP", codec, p.Group.Value)
		}
	}
}

// A music file's media info has an audio codec and no video, and its name is
// judged as an album: the name must come back as it went in.
func TestJudgeNameLeavesMusicAlone(t *testing.T) {
	for _, codec := range []string{"flac", "mp3"} {
		name := "Artist - Album (2020)"
		if got := JudgeName(name, map[string]any{"audio_codec": codec}); got != name {
			t.Errorf("codec %q: judged %q, want %q", codec, got, name)
		}
	}
}

// An episode named without any quality gets its audio too, after the
// inspected resolution.
func TestJudgeNameAudioWithoutQuality(t *testing.T) {
	mi := map[string]any{"video_codec": "hevc", "resolution": "1080p", "audio_codec": "truehd"}
	p := releasename.Parse(JudgeName("Show - S01E02 - Title", mi), releasename.Hints{})
	if p.Audio.Format != "truehd" || p.Resolution.Value != 1080 {
		t.Errorf("got audio %q at %d, want truehd at 1080", p.Audio.Format, p.Resolution.Value)
	}
}
