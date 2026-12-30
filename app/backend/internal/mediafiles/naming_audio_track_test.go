package mediafiles

import (
	"encoding/json"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// storedInfo is media facts as Rename files reads them back from the
// database, so the audio track list is plain JSON values.
func storedInfo(t *testing.T, info map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func audioTrack(codec, channels, language string, extra bool) map[string]any {
	return map[string]any{"codec": codec, "channels": channels, "language": language, "extra": extra}
}

func TestNamingAudioTrackChoice(t *testing.T) {
	// A Hungarian AAC 2.0 track first and default, then the English tracks.
	reporter := []map[string]any{
		audioTrack("aac", "2.0", "hu", false),
		audioTrack("truehd", "7.1", "en", false),
		audioTrack("ac3", "5.1", "en", false),
		audioTrack("eac3", "7.1", "en", false),
		audioTrack("ac3", "2.0", "en", true),
	}
	for _, c := range []struct {
		name, original         string
		tracks                 []map[string]any
		codec, audio, channels string
	}{
		{"best track in the original language", "en", reporter, "truehd", "TrueHD", "7.1"},
		{"original language not known", "", reporter, "truehd", "TrueHD", "7.1"},
		{"original language on no track", "ja", reporter, "truehd", "TrueHD", "7.1"},
		{"original language beats a better codec", "hu", reporter, "aac", "AAC", "2.0"},
		{"commentary first", "", []map[string]any{audioTrack("eac3", "2.0", "en", true), audioTrack("ac3", "5.1", "en", false)}, "ac3", "AC3", "5.1"},
		{"only commentary", "", []map[string]any{audioTrack("eac3", "2.0", "en", true)}, "eac3", "EAC3", "2.0"},
		{"single track", "en", []map[string]any{audioTrack("dts", "5.1", "en", false)}, "dts", "DTS", "5.1"},
		{"same codec, more channels", "", []map[string]any{audioTrack("ac3", "2.0", "en", false), audioTrack("ac3", "5.1", "en", false)}, "ac3", "AC3", "5.1"},
		{"a tie keeps the first", "", []map[string]any{audioTrack("ac3", "5.1", "fr", false), audioTrack("ac3", "5.1", "en", false)}, "ac3", "AC3", "5.1"},
		{"PCM beats AC3", "", []map[string]any{audioTrack("ac3", "5.1", "en", false), audioTrack("pcm", "2.0", "en", false)}, "pcm", "PCM", "2.0"},
		{"DTS 5.1 beats stereo FLAC", "", []map[string]any{audioTrack("dts", "5.1", "en", false), audioTrack("flac", "2.0", "en", false)}, "dts", "DTS", "5.1"},
		{"DTS 5.1 beats stereo PCM", "", []map[string]any{audioTrack("pcm", "2.0", "en", false), audioTrack("dts", "5.1", "en", false)}, "dts", "DTS", "5.1"},
		{"TrueHD beats DTS", "", []map[string]any{audioTrack("dts", "7.1", "en", false), audioTrack("truehd", "5.1", "en", false)}, "truehd", "TrueHD", "5.1"},
		{"ALAC beats MP3", "", []map[string]any{audioTrack("alac", "5.1", "en", false), audioTrack("mp3", "2.0", "en", false)}, "alac", "ALAC", "5.1"},
		{"Chinese codes match", "cn", []map[string]any{audioTrack("truehd", "7.1", "en", false), audioTrack("ac3", "5.1", "zh", false)}, "ac3", "AC3", "5.1"},
		{"no track list read yet", "en", nil, "aac", "AAC", "2.0"},
	} {
		info := map[string]any{"audio_codec": "aac", "audio_channels": "2.0"}
		if c.tracks != nil {
			info["audio_track_list"] = c.tracks
		}
		info = storedInfo(t, info)
		SetMainAudio(info, c.original)
		if info["audio_codec"] != c.codec || info["audio_channels"] != c.channels {
			t.Errorf("%s: facts %v %v, want %q %q", c.name, info["audio_codec"], info["audio_channels"], c.codec, c.channels)
		}
		f := FactsFrom("Movie", 2024, nil, releasename.Parse("scrambled", releasename.Hints{}), "", ".mkv")
		f.AddMedia(info)
		if f.Audio != c.audio || f.Channels != c.channels {
			t.Errorf("%s: got %q %q, want %q %q", c.name, f.Audio, f.Channels, c.audio, c.channels)
		}
	}
}

// The file name of a release whose first audio track is not its main one is
// named from the main one, with the Atmos the release name gives it.
func TestNamingAudioTrackFileName(t *testing.T) {
	s := NamingDefaults()
	s.FilePattern = "{Movie CleanTitle} {(Release Year)} - {[Mediainfo AudioCodec}{ Mediainfo AudioChannels]}"
	release := "I Saw the TV Glow 2024 2160p NF WEB-DL TrueHD 7.1 Atmos DV HDR H.265-gyontato"
	info := map[string]any{"audio_codec": "aac", "audio_channels": "2.0", "audio_track_list": []map[string]any{
		audioTrack("aac", "2.0", "hu", false),
		audioTrack("truehd", "7.1", "en", false),
		audioTrack("ac3", "5.1", "en", false),
		audioTrack("eac3", "7.1", "en", false),
		audioTrack("ac3", "2.0", "en", true),
	}}
	// The file keeps the release name, or only the download had it.
	for _, name := range []string{release, ""} {
		f := FactsFrom("I Saw the TV Glow", 2024, nil, releasename.Parse(name, releasename.Hints{}), name, ".mkv").WithTorrent(release)
		stored := storedInfo(t, info)
		SetMainAudio(stored, "en")
		f.AddMedia(stored)
		want := "I Saw the TV Glow (2024) - [TrueHD Atmos 7.1].mkv"
		if got := FileName(s, f); got != want {
			t.Errorf("release %q:\n got  %q\n want %q", name, got, want)
		}
	}
}

// The codec and the channels in the name come from the same track, also
// when the release name gives another codec, other channels or both.
func TestNamingAudioSameTrackAsRelease(t *testing.T) {
	info := map[string]any{"audio_codec": "truehd", "audio_channels": "7.1", "audio_track_list": []any{}}
	noChannels := map[string]any{"audio_codec": "truehd"}
	for _, c := range []struct {
		name, release   string
		info            map[string]any
		audio, channels string
	}{
		{"another codec", "Movie.2024.1080p.WEB-DL.AAC2.0.H.264-GRP", info, "TrueHD", "7.1"},
		{"other channels", "Movie.2024.1080p.BluRay.TrueHD.5.1.x264-GRP", info, "TrueHD", "7.1"},
		{"a finer codec stays", "Movie.2024.1080p.BluRay.DTS-HD.MA.7.1.x264-GRP", map[string]any{"audio_codec": "dts", "audio_channels": "5.1", "audio_track_list": []any{}}, "DTS-HD", "5.1"},
		{"no track list read yet", "Movie.2024.1080p.BluRay.DTS-HD.MA.7.1.x264-GRP", map[string]any{"audio_codec": "dts", "audio_channels": "5.1"}, "DTS-HD", "7.1"},
		{"a 4.1 track counted as 5.0", "Movie.1979.1080p.BluRay.DTS-HD.MA.4.1.x264-GRP", map[string]any{"audio_codec": "dts", "audio_channels": "5.0", "audio_track_list": []any{}}, "DTS-HD", "4.1"},
		{"another codec, channels not read", "Movie.2024.1080p.WEB-DL.AAC2.0.H.264-GRP", noChannels, "TrueHD", ""},
		{"same codec, channels not read", "Movie.2024.1080p.BluRay.TrueHD.5.1.x264-GRP", noChannels, "TrueHD", "5.1"},
		{"nothing read", "Movie.2024.1080p.WEB-DL.AAC2.0.H.264-GRP", map[string]any{}, "AAC", "2.0"},
	} {
		f := FactsFrom("Movie", 2024, nil, releasename.Parse(c.release, releasename.Hints{}), c.release, ".mkv")
		f.AddMedia(c.info)
		if f.Audio != c.audio || f.Channels != c.channels {
			t.Errorf("%s: got %q %q, want %q %q", c.name, f.Audio, f.Channels, c.audio, c.channels)
		}
	}
}
