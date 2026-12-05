package releasename

import (
	"slices"
	"testing"
)

// A German Source's default language must not turn German subtitles back
// into German audio (#1242).
func TestGermanSubsOnGermanSource(t *testing.T) {
	h := Hints{NoLanguage: []string{"de"}}
	for _, c := range []struct {
		name string
		want []string
	}{
		{"Movie.2019.OmU.1080p.WEB.H264-GRP", nil},
		{"Movie.2019.German.OmU.1080p.WEB.H264-GRP", nil},
		{"Show.S01E01.German.Subbed.1080p.WEB.H264-GRP", nil},
		{"Show.S01E01.English.Subs.1080p.WEB.H264-GRP", []string{"de"}},
		{"Show.S01E01.1080p.WEB.H264-GRP", []string{"de"}},
	} {
		if got := Parse(c.name, h).Languages; !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
