package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A 2160p file renamed without "HDR" is judged by the HDR its video track
// carries, so it is not scored as 4K SDR.
func TestJudgeNameReadsInspectedHDR(t *testing.T) {
	name := "The Book of Boba Fett (2021) - 1x01 - Chapter 1.mkv"
	cases := []struct {
		hdr  string
		want []string
		sdr  bool
	}{
		{"HDR10", []string{"hdr10"}, false},
		{"HLG", []string{"hlg"}, false},
		{"DV", []string{"dv"}, false},
		{"DV+HDR10", []string{"dv", "hdr10"}, false},
		{"", nil, true},
	}
	for _, c := range cases {
		mi := map[string]any{RecordedQualityKey: "WEBDL-2160p", "resolution": "2160p"}
		if c.hdr != "" {
			mi["hdr"] = c.hdr
		}
		p := releasename.Parse(JudgeName(name, mi), releasename.Hints{})
		for _, w := range c.want {
			if !slices.Contains(p.HDR.Value, w) {
				t.Errorf("hdr %q: got %v, want %s", c.hdr, p.HDR.Value, w)
			}
		}
		if got, _ := traitMatches("sdr_4k", p); got != c.sdr {
			t.Errorf("hdr %q: sdr_4k = %v, want %v", c.hdr, got, c.sdr)
		}
	}
	// The name wins when it already names HDR.
	mi := map[string]any{"hdr": "HDR10"}
	p := releasename.Parse(JudgeName("Movie.2020.2160p.WEB-DL.DV.x265-GRP", mi), releasename.Hints{})
	if !slices.Equal(p.HDR.Value, []string{"dv"}) {
		t.Errorf("named DV: got %v, want [dv]", p.HDR.Value)
	}
}
