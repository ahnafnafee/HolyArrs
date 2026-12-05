package mediafiles

import "testing"

// A Radarr pattern whose audio codec and channels share one pair of brackets
// names mono as 1.0, and keeps its brackets balanced when either is unknown.
func TestSharedAudioBrackets(t *testing.T) {
	s := NamingDefaults()
	s.FilePattern = "{Movie CleanTitle} {(Release Year)} - {[Quality Full]}{[Mediainfo AudioCodec}{ Mediainfo AudioChannels]}{[Mediainfo VideoCodec]}{-Release Group}"
	f := NameFacts{Title: "Old Film", Year: 1950, Step: "1080p_bluray", VideoCodec: "x264", Group: "GROUP", Ext: ".mkv"}
	for _, c := range []struct{ audio, channels, want string }{
		{"FLAC", "1.0", "Old Film (1950) - [Bluray-1080p][FLAC 1.0][x264]-GROUP.mkv"},
		{"FLAC", "", "Old Film (1950) - [Bluray-1080p][FLAC][x264]-GROUP.mkv"},
		{"", "1.0", "Old Film (1950) - [Bluray-1080p][1.0][x264]-GROUP.mkv"},
		{"", "", "Old Film (1950) - [Bluray-1080p][x264]-GROUP.mkv"},
	} {
		f.Audio, f.Channels = c.audio, c.channels
		if got := FileName(s, f); got != c.want {
			t.Errorf("%q %q:\n got  %q\n want %q", c.audio, c.channels, got, c.want)
		}
	}
}
