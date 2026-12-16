package metadata

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata/youtube"
)

// 4K is AV1 only on YouTube: taken for a 4K setting, never below it, and
// at the same size H.264 wins so more TVs play it.
func TestPickSavedFourK(t *testing.T) {
	u := "https://rr1---sn-x.googlevideo.com/videoplayback"
	v := youtube.Video{
		Formats: []youtube.Format{
			{URL: u, Width: 3840, Height: 2160, MimeType: `video/mp4; codecs="av01.0.13M.08"`, Size: 7},
			{URL: u, Width: 1920, Height: 1080, MimeType: `video/mp4; codecs="avc1.64002A"`, AVC: true, Size: 5},
			{URL: u, Width: 1920, Height: 1080, MimeType: `video/mp4; codecs="av01.0.09M.08"`, Size: 9},
		},
		Sounds: []youtube.Sound{{URL: u, Bitrate: 1}},
	}
	for _, c := range []struct {
		max, want int
		avc       bool
	}{{2160, 2160, false}, {1080, 1080, true}, {720, 0, false}} {
		p, _, ok := pickSaved(v, "", c.max)
		if c.want == 0 {
			if ok {
				t.Errorf("max %d picked %dp", c.max, p.Height)
			}
			continue
		}
		if !ok || p.Height != c.want || p.AVC != c.avc {
			t.Errorf("max %d: got %dp avc=%v", c.max, p.Height, p.AVC)
		}
	}
}
