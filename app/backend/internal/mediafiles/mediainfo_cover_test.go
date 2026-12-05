package mediafiles

import "testing"

// A cover stored as a video track does not hide the video's own format, in either order.
func TestCoverTrackIsNotVideo(t *testing.T) {
	video := Track{Kind: "video", Codec: "V_MPEGH/ISO/HEVC", Format: "hevc", Width: 1920, Height: 1080}
	cover := Track{Kind: "video", Codec: "V_MJPEG", Width: 600, Height: 800}
	for _, tracks := range [][]Track{{video, cover}, {cover, video}} {
		i := buildInfo(headers{container: "matroska", tracks: tracks}, 1)
		if i.VideoCodec != "hevc" || i.Width != 1920 || i.Status != "complete" {
			t.Errorf("%+v", i)
		}
	}
	if i := buildInfo(headers{tracks: []Track{cover}}, 1); i.Width != 600 {
		t.Errorf("only a picture track: %+v", i)
	}
}
