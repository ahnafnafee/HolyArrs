package releasename

import (
	"strings"
	"testing"
)

// #2550: "-GROUP.heb" is a Hebrew-subtitle upload of the group's release.
// The suffix names no audio language and is not part of the group.
func TestParseHebUploadSuffix2550(t *testing.T) {
	for _, c := range []struct{ name, title, group, langs string }{
		{"A.Quiet.Place.Day.One.2024.2160p.WEB-DL.DDPA5.1.HDR.DV.HEVC-FLUX.heb", "A Quiet Place Day One", "FLUX", ""},
		{"A Quiet Place Day One 2024 2160p WEB-DL DDPA5 1 HDR DV HEVC-FLUX heb", "A Quiet Place Day One", "FLUX", ""},
		{"A_Quiet_Place_Day_One_2024_2160p_WEB-DL_HEVC-FLUX_heb", "A Quiet Place Day One", "FLUX", ""},
		{"Movie.2024.1080p.WEB-DL.H264-FLUX.HEB", "Movie", "FLUX", ""},
		{"Movie.2024.1080p.WEB-DL.H264-FLUX.heb.mkv", "Movie", "FLUX", ""},
		{"Show.S01E02.1080p.WEB-DL.H264-FLUX.heb", "Show", "FLUX", ""},
		// The audio language written before the group still counts.
		{"Movie.2024.1080p.WEB.English-GRP.heb", "Movie", "GRP", "en"},
		{"Movie.2024.HEBREW.1080p.WEB-DL-FLUX.heb", "Movie", "FLUX", "he"},
		{"Movie.2024.HEB.1080p.WEB-DL-FLUX", "Movie", "FLUX", "he"},
		{"Movie.2024.1080p.WEB-DL.HebDub-FLUX.heb", "Movie", "FLUX", "he"},
		// A group called HEB is still the group.
		{"Movie.2024.1080p.WEB-DL.x264-HEB", "Movie", "HEB", ""},
		// Other words after the group are left as they were.
		{"Movie.2024.1080p.WEB-DL.x264-FLUX.rus", "Movie", "FLUX", "ru"},
	} {
		r := Parse(c.name, Hints{})
		if got := strings.Join(r.Languages, " "); r.Title.Value != c.title || r.Group.Value != c.group || got != c.langs {
			t.Errorf("%s: title %q group %q languages %q, want %q %q %q", c.name, r.Title.Value, r.Group.Value, got, c.title, c.group, c.langs)
		}
	}
}
