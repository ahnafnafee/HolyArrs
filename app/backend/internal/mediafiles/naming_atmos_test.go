package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func TestNamingAtmosFromRelease(t *testing.T) {
	for _, tc := range []struct{ name, codec, want string }{
		{"Movie.DDPA5.1", "eac3", "EAC3 Atmos"},
		{"Movie.TrueHD.7.1.Atmos", "truehd", "TrueHD Atmos"},
		{"Movie.DDP5.1", "eac3", "EAC3"},
		{"Movie.TrueHD.7.1.Atmos", "aac", "AAC"},
	} {
		f := FactsFrom("Movie", 2024, nil, releasename.Parse("scrambled", releasename.Hints{}), tc.name, ".mkv")
		f.AddMedia(map[string]any{"audio_codec": tc.codec})
		if f.Audio != tc.want {
			t.Errorf("%s/%s: got %q want %q", tc.name, tc.codec, f.Audio, tc.want)
		}
	}
}
