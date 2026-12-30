package mediafiles

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"

// fourKTrait answers the traits about what a 2160p name says of its picture.
func fourKTrait(trait string, p releasename.Result) (bool, string) {
	fourK := p.Resolution.Value >= 2160
	if trait == "h264_4k" {
		// Real 4K is HEVC, VP9 or AV1; H.264 at 2160p is almost always a
		// 1080p source scaled up, with the odd real encode among them.
		return fourK && p.Codec.Value == "h264" && p.Codec.Conf == releasename.Sure,
			"is 4K coded as H.264 (likely a 1080p source scaled up)"
	}
	// sdr_4k: no HDR word in the name, often worse than a good 1080p.
	return fourK && len(p.HDR.Value) == 0, "is 4K without HDR (SDR)"
}
