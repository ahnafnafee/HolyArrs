package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// The download name or the file's current name can carry Atmos when the
// release name kept for the file does not.
func TestNamingAtmosOtherNames(t *testing.T) {
	for _, tc := range []struct{ release, torrent, file, codec, want string }{
		{"Movie.2024.2160p.WEB-DL.DDP5.1-G", "Movie.2024.2160p.WEB-DL.DDPA5.1-G", "", "eac3", "EAC3 Atmos"},
		{"", "", "Movie (2024) - [WEBDL-2160p][EAC3 Atmos 5.1][DV HDR10][h265]-FLUX.mkv", "eac3", "EAC3 Atmos"},
		{"", "", "Movie (2024) - [Bluray-2160p][TrueHD Atmos 7.1][h265]-G.mkv", "truehd", "TrueHD Atmos"},
		{"", "", "Movie (2024) - [WEBDL-2160p][EAC3 Atmos 5.1]-G.mkv", "aac", "AAC"},
		{"", "", "Movie (2024) - [WEBDL-1080p][DTS-HD MA 5.1]-G.mkv", "dts", "DTS"},
		{"Movie.2024.TrueHD.Atmos-G", "", "Movie (2024) - [TrueHD Atmos]-G.mkv", "truehd", "TrueHD Atmos"},
	} {
		f := FactsFrom("Movie", 2024, nil, releasename.Parse(tc.release, releasename.Hints{}), tc.release, ".mkv")
		f.Torrent = tc.torrent
		f.AddMedia(map[string]any{"audio_codec": tc.codec})
		f.AddAtmos(tc.file)
		f.AddAtmos(tc.file) // twice stays one Atmos
		if f.Audio != tc.want {
			t.Errorf("%q %q %q/%s: got %q want %q", tc.release, tc.torrent, tc.file, tc.codec, f.Audio, tc.want)
		}
	}
}
