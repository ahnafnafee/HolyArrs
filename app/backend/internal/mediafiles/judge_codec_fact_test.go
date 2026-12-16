package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// #1814: a file transcoded after download keeps its old name; the codec the
// inspection read is what the file is judged by.
func TestJudgeNameInspectedCodecWins(t *testing.T) {
	cases := []struct{ name, vc, want string }{
		{"Movie.2020.1080p.BluRay.x264-GRP", "hevc", "h265"},
		{"Movie 2020 1080p WEB-DL H.264-GRP", "hevc", "h265"},
		{"Movie.2020.1080p.BluRay.VC-1.DTS-HD.MA.5.1-GRP", "hevc", "h265"},
		{"Show - S01E02 - Title", "hevc", "h265"},
		{"Movie.2020.1080p.BluRay.x265-GRP", "h264", "h264"},
		{"Movie.2020.1080p.BluRay.x264-GRP", "", "h264"},      // no inspected codec: the name decides
		{"Movie.2020.1080p.BluRay.x264-GRP", "weird", "h264"}, // unknown codec: the name decides
	}
	for _, c := range cases {
		info := map[string]any{"resolution": "1080p"}
		if c.vc != "" {
			info["video_codec"] = c.vc
		}
		j := JudgeName(c.name, info)
		p := releasename.Parse(j, releasename.Hints{})
		if p.Codec.Value != c.want {
			t.Errorf("%q with %q: judged %q, codec %q, want %q", c.name, c.vc, j, p.Codec.Value, c.want)
		}
		if g0 := releasename.Parse(c.name, releasename.Hints{}).Group.Value; p.Group.Value != g0 {
			t.Errorf("%q: group %q, want %q", c.name, p.Group.Value, g0)
		}
		if s0 := releasename.Parse(c.name, releasename.Hints{}).Source.Value; s0 != "" && p.Source.Value != s0 {
			t.Errorf("%q: source %q, want %q (source stays from the name)", c.name, p.Source.Value, s0)
		}
	}
}

// Adversarial names: a codec-looking word in the title, glued words, the
// codec next to the group, and a downscaled 4K file.
func TestJudgeNameInspectedFactsOddNames(t *testing.T) {
	cases := []struct {
		name   string
		info   map[string]any
		codec  string
		res    int
		group  string
		source string
	}{
		{"Movie.2160p.UHD.BluRay.x265-GRP", map[string]any{"video_codec": "hevc", "resolution": "1080p"}, "h265", 1080, "GRP", "bluray"},
		{"Show.S01E02.1080p.WEB.H264-x264GRP", map[string]any{"video_codec": "hevc", "resolution": "1080p"}, "h265", 1080, "x264GRP", "web_dl"},
		{"Show.S01E02.1080p.WEB.h.264-GRP", map[string]any{"video_codec": "av1", "resolution": "720p"}, "av1", 720, "GRP", "web_dl"},
		{"Movie.2020.1080p.BluRay.x264.x264-GRP", map[string]any{"video_codec": "hevc"}, "h265", 1080, "GRP", "bluray"},
		{"[SubGroup] Show - 01 [1080p][HEVC]", map[string]any{"video_codec": "h264", "resolution": "1080p"}, "h264", 1080, "SubGroup", ""},
	}
	for _, c := range cases {
		p0 := releasename.Parse(c.name, releasename.Hints{})
		j := JudgeName(c.name, c.info)
		p := releasename.Parse(j, releasename.Hints{})
		if p.Codec.Value != c.codec || p.Resolution.Value != c.res {
			t.Errorf("%q: judged %q as %s %dp, want %s %dp", c.name, j, p.Codec.Value, p.Resolution.Value, c.codec, c.res)
		}
		if p.Group.Value != p0.Group.Value || p.Source.Value != p0.Source.Value {
			t.Errorf("%q: judged %q changed group %q->%q or source %q->%q", c.name, j, p0.Group.Value, p.Group.Value, p0.Source.Value, p.Source.Value)
		}
	}
	// HDR stays with the name: the reader cannot see HDR10+.
	p := releasename.Parse(JudgeName("Movie.2160p.WEB-DL.HDR10+.x265-GRP", map[string]any{"hdr": "HDR10", "video_codec": "hevc"}), releasename.Hints{})
	if len(p.HDR.Value) != 1 || p.HDR.Value[0] != "hdr10plus" {
		t.Errorf("HDR10+ name with an HDR10 read: got %v", p.HDR.Value)
	}
}

func TestOwnedQualityUsesInspectedCodec(t *testing.T) {
	q := OwnedQuality("Movie.2020.1080p.BluRay.x264-GRP", map[string]any{"video_codec": "hevc", "resolution": "1080p"})
	if q.Codec != "h265" || q.Source != "bluray" || q.Resolution != 1080 {
		t.Fatalf("got %+v", q)
	}
}
