package mediafiles

import "testing"

func TestNameAudio(t *testing.T) {
	name := func(s string) *string { return &s }
	for _, c := range []struct {
		release *string
		path    string
		codec   string
		want    string
	}{
		{name("Movie.2020.2160p.BluRay.TrueHD.Atmos.7.1-GRP"), "Movie (2020)/Movie.mkv", "truehd", "atmos"},
		{nil, "Movie (2020)/Movie.2020.1080p.WEB-DL.DDPA.5.1-GRP.mkv", "eac3", "atmos"},
		{name("Movie.2020.1080p.BluRay.DTS.X.7.1-GRP"), "Movie.mkv", "dts", "dts:x"},
		{name("Movie.2020.1080p.BluRay.DTS.x264-GRP"), "Movie.mkv", "dts", ""},
		{name("Movie.2020.2160p.BluRay.Atmos-GRP"), "Movie.mkv", "aac", ""},
		{nil, "Movie (2020)/Movie.mkv", "truehd", ""},
	} {
		f := File{ReleaseName: c.release, RelativePath: c.path, MediaInfo: map[string]any{"audio_codec": c.codec}}
		NameAudio(&f)
		if f.Quality.Audio != c.want {
			t.Errorf("%v %s %s: got %q, want %q", c.release, c.path, c.codec, f.Quality.Audio, c.want)
		}
	}
}
