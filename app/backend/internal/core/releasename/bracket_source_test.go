package releasename

import (
	"slices"
	"testing"
)

// Tags and the group in one last bracket ("[DV.WEB-GROUP]") read the same
// as without the brackets: the source, the HDR kinds and the group.
func TestParseTagsAndGroupInLastBracket(t *testing.T) {
	cases := []struct {
		name, title, source, group string
		hdr                        []string
	}{
		{"Show.S01E01.2160p.[DV.WEB-GROUP].mkv", "Show", "web_dl", "GROUP", []string{"dv"}},
		{"Show.S01E01.2160p.DV.WEB-GROUP.mkv", "Show", "web_dl", "GROUP", []string{"dv"}},
		{"Show.S01E01.2160p.[HDR10.WEB-GROUP].mkv", "Show", "web_dl", "GROUP", []string{"hdr10"}},
		{"Show.S01E01.2160p.HDR10.WEB-GROUP.mkv", "Show", "web_dl", "GROUP", []string{"hdr10"}},
		{"Show.S01E01.2160p.[DV.HDR10.WEB-GROUP].mkv", "Show", "web_dl", "GROUP", []string{"dv", "hdr10"}},
		{"Show.S01E01.2160p.DV.HDR10.WEB-GROUP.mkv", "Show", "web_dl", "GROUP", []string{"dv", "hdr10"}},
		{"Show.S01E01.2160p.[DV WEB-GROUP].mkv", "Show", "web_dl", "GROUP", []string{"dv"}},
		{"Movie.2023.2160p.[DV.WEB-GROUP].mkv", "Movie", "web_dl", "GROUP", []string{"dv"}},
		{"Movie.2023.2160p.DV.WEB-GROUP.mkv", "Movie", "web_dl", "GROUP", []string{"dv"}},
		{"Movie.2023.2160p.[HDR10.WEB-DL-GROUP].mkv", "Movie", "web_dl", "GROUP", []string{"hdr10"}},
		// One word in the last bracket is still the group.
		{"Movie.2020.1080p.BluRay.x264.[YTS-AG].mkv", "Movie", "bluray", "YTS-AG", nil},
	}
	// A last bracket of plain words or tags after a real group is not read
	// as the group.
	for _, name := range []string{
		"Show.S01E01.1080p.WEB-DL.x264-GRP.[Eng.Multi-Subs].mkv",
		"Show.S01E01.1080p.WEB-DL.x264-GRP [AAC.2.0-Stereo].mkv",
		"Movie.2020.1080p.BluRay.x264-GRP [Directors.Cut-Edition].mkv",
		"Movie.2023.[2160p.DV.Spider-Man].mkv",
	} {
		if g := Parse(name, Hints{}).Group.Value; g == "Subs" || g == "Stereo" || g == "Edition" || g == "Man" {
			t.Errorf("%s: group %q read from the last bracket", name, g)
		}
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{})
		if r.Title.Value != c.title || r.Source.Value != c.source || r.Group.Value != c.group || !slices.Equal(r.HDR.Value, c.hdr) {
			t.Errorf("%s:\n got title %q source %q group %q hdr %v\nwant title %q source %q group %q hdr %v",
				c.name, r.Title.Value, r.Source.Value, r.Group.Value, r.HDR.Value, c.title, c.source, c.group, c.hdr)
		}
	}
}
