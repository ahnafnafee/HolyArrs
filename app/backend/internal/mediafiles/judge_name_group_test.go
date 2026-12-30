package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// The facts read from the file are added after the name. A group inside the
// last bracket still reads then, and the facts count as they do for "-GROUP".
func TestJudgeNameKeepsGroupInsideTags(t *testing.T) {
	for _, info := range []map[string]any{
		{"video_codec": "hevc", "resolution": "2160p", "hdr": "HDR10"},
		{"video_codec": "hevc", "resolution": "2160p", "hdr": "DV+HDR10"},
		{"video_codec": "hevc", "resolution": "2160p", "audio_codec": "truehd"},
		{"video_codec": "hevc", "resolution": "2160p", "audio_codec": "eac3"},
		{"video_codec": "hevc", "resolution": "2160p", "audio_codec": "dts"},
		{"video_codec": "h264", "resolution": "1080p", "audio_codec": "aac", "hdr": "HLG"},
	} {
		read := func(name string) releasename.Result {
			return releasename.Parse(JudgeName(name, info), releasename.Hints{})
		}
		for _, title := range []string{"Some Movie (2026)", "Some Show (2026) S01E02"} {
			got := read(title + " (2160p WEB-DL H265 English - HONE)")
			want := read(title + " 2160p WEB-DL H265 English-HONE")
			if got.Group.Value != "HONE" {
				t.Errorf("%s %v: group %q, want HONE", title, info, got.Group.Value)
			}
			if got.Audio != want.Audio || len(got.HDR.Value) != len(want.HDR.Value) || got.Codec.Value != want.Codec.Value || got.Resolution.Value != want.Resolution.Value {
				t.Errorf("%s %v: read %v %v %s %d, want %v %v %s %d", title, info, got.Audio, got.HDR.Value, got.Codec.Value, got.Resolution.Value,
					want.Audio, want.HDR.Value, want.Codec.Value, want.Resolution.Value)
			}
		}
	}
}
