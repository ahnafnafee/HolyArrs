package releasename

import (
	"slices"
	"testing"
)

// Russian trackers join the codec, resolution and HDR words with "/" or ","
// ("[H.265/2160p] [4K, SDR, 10-bit]") and put " / " before the season.
func TestIssue3184JoinedQualityWords(t *testing.T) {
	const show, movie = "MobLand S02E01 WEB-DL ", "Nocturne (2026) WEB-DL "
	for _, c := range []struct {
		name, title, codec string
		res                int
	}{
		{"Король Талсы / Tulsa King  / S4E1-5 of 10 (2026) WEB-DL [H.265/2160p] [4K, SDR, 10-bit]  HDRezka, Lostfilm, TVShows (обновляемая)", "Король Талсы / Tulsa King", "h265", 2160},
		{"Гангстерленд / MobLand  / S2E1-10 of 10 (2026) WEB-DL [H.264/1080p]", "Гангстерленд / MobLand", "h264", 1080},
		{"Ноктюрн / Nocturne (2026) WEB-DL [H.265/2160p]", "Ноктюрн / Nocturne", "h265", 2160},
		// Lists that Sonarr 4.0.20 and Radarr 6.4.4 read the same size from.
		{show + "[H265/2160p]", "MobLand", "h265", 2160},
		{show + "[HEVC/2160p]", "MobLand", "h265", 2160},
		{show + "[x.265/1080p]", "MobLand", "h265", 1080},
		{show + "[1080p/x.265]", "MobLand", "h265", 1080},
		{show + "[1080p/H.264]", "MobLand", "h264", 1080},
		{show + "[HEVC/2160p/HDR]", "MobLand", "h265", 2160},
		{show + "[H.265/HDR/2160p]", "MobLand", "h265", 2160},
		{show + "[2160p/HDR]", "MobLand", "", 2160},
		{show + "[VP9/2160p]", "MobLand", "vp9", 2160},
		{show + "[2160p, HEVC, HDR10]", "MobLand", "h265", 2160},
		{show + "[1080p, H.264, SDR]", "MobLand", "h264", 1080},
		{"MobLand S02E01 [WEB-DL/2160p]", "MobLand", "", 2160},
		{"MobLand S02E01 HDTVRip [XviD/720p]", "MobLand", "xvid", 720},
		{show + "[HDR/2160p]", "MobLand", "", 2160},
		{show + "[AV1/2160p]", "MobLand", "av1", 2160},
		{movie + "[HEVC/2160p/HDR]", "Nocturne", "h265", 2160},
		{"Ноктюрн / Nocturne / (2026) WEB-DL [H.265/2160p]", "Ноктюрн / Nocturne", "h265", 2160},
		{"Nocturne (2026) BDRemux [H.264/1080p]", "Nocturne", "h264", 1080},
		{show + "[1080p/2160p]", "MobLand", "", 1080},
		{movie + "[1080p/2160p]", "Nocturne", "", 1080},
		{"Nocturne 1080p/H.264 WEB-DL", "Nocturne", "h264", 1080}, // no year to end the title
		// They read these web releases as 480p.
		{show + "[4K, SDR, 10-bit]", "MobLand", "", 2160},
		{show + "[4K/HEVC]", "MobLand", "h265", 2160},
		{show + "[H.265/4K]", "MobLand", "h265", 2160},
		{show + "[4K/H.265]", "MobLand", "h265", 2160},
		{show + "[x265/4K]", "MobLand", "h265", 2160},
		{show + "[4K/SDR]", "MobLand", "", 2160},
		{movie + "[4K, SDR, 10-bit]", "Nocturne", "", 2160},
		// The 4K master of a disc rip is not its size, and a number wins.
		{"Nocturne (2026) BDRip [4K, Remaster]", "Nocturne", "", 480},
		{"Nocturne (2026) BDRip 1080p [4K, Remaster]", "Nocturne", "", 1080},
		{"Nocturne (2026) HDRip [4K, Remaster]", "Nocturne", "", 720},
		{"Nocturne (2026) WEB-DL 1080p [4K, SDR]", "Nocturne", "", 1080},
		// A slash or comma inside a real title stays.
		{"AC/DC S01E01 1080p WEB-DL", "AC/DC", "", 1080},
		{"Fate/stay night S01E01 [HEVC/1080p]", "Fate/stay night", "h265", 1080},
		{"24/7 S01E01 720p HDTV", "24/7", "", 720},
		{"Face/Off (1997) BluRay [H.264/1080p]", "Face/Off", "h264", 1080},
		{"V/H/S (2012) BluRay 1080p", "V/H/S", "", 1080},
		{"50/50 (2011) BluRay 1080p", "50/50", "", 1080},
		{"Me, Myself & Irene (2000) BluRay 1080p", "Me, Myself & Irene", "", 1080},
	} {
		p := Parse(c.name, Hints{})
		if p.Title.Value != c.title || p.Resolution.Value != c.res || p.Codec.Value != c.codec || p.Group.Value != "" {
			t.Errorf("%q: got title %q, %dp %q, group %q", c.name, p.Title.Value, p.Resolution.Value, p.Codec.Value, p.Group.Value)
		}
	}
}

func TestIssue3184JoinedWordsBesidesTheSize(t *testing.T) {
	for name, hdr := range map[string][]string{
		"MobLand S02E01 WEB-DL [HEVC/2160p/HDR]":    {"hdr10"},
		"MobLand S02E01 WEB-DL [4K, HDR10, 10-bit]": {"hdr10"},
		"MobLand S02E01 WEB-DL 2160p [DV/HDR10+]":   {"dv", "hdr10plus"},
		"MobLand S02E01 WEB-DL [4K, SDR, 10-bit]":   nil,
	} {
		if p := Parse(name, Hints{}); !slices.Equal(p.HDR.Value, hdr) {
			t.Errorf("%q: HDR %v, want %v", name, p.HDR.Value, hdr)
		}
	}
	// A list never outranks a size written on its own, and of two the lower
	// counts. It stays sure, so a file that is less is still refused.
	for name, res := range map[string]int{
		"Nocturne (2026) BDRip 1080p [2160p, Remaster]": 1080,
		"Nocturne (2026) WEBDL-1080p [HEVC/2160p]":      1080,
		"Nocturne (2026) BDRip 1080 [2160p, Remaster]":  1080,
		"Nocturne (2026) WEB-DL [1080p, 2160p]":         2160, // as before
		"MobLand S02E01 WEB-DL 2160p [1080p/720p]":      2160,
		"MobLand S02E01 WEB-DL [2160p/1080p]":           1080,
	} {
		if p := Parse(name, Hints{}); p.Resolution != sure(res) {
			t.Errorf("%q: %+v, want %dp", name, p.Resolution, res)
		}
	}
	// Languages joined the same way still read.
	if p := Parse("Nocturne (2026) WEB-DL [H.265/2160p] 2xUkr/Eng | Sub Ukr/Eng", Hints{}); !slices.Equal(p.Languages, []string{"uk", "en"}) {
		t.Errorf("languages %v", p.Languages)
	}
}

// A source in the list is read with the size beside it: a cam must not pass
// for a TV copy.
func TestIssue3184SourceInAJoinedList(t *testing.T) {
	for name, want := range map[string]string{
		"Nocturne (2026) [CAMRip, 1080p, H.264]":     "cam",
		"Nocturne (2026) [CAMRip/H.264/1080p]":       "cam",
		"Nocturne (2026) [TS, 1080p, x264]":          "telesync",
		"Nocturne (2026) [WEB-DL, 1080p, H.264]":     "web_dl",
		"Nocturne (2026) [BDRemux/H.265/2160p]":      "remux",
		"MobLand S02E01 [HDTV, 1080p, H.264]":        "tv",
		"MobLand S02E01 The Web, Part 2 1080p HDTV":  "tv",
		"MobLand S02E01 The Web, Part 2 1080p H.264": "",
	} {
		if p := Parse(name, Hints{}); p.Source.Value != want || p.Resolution.Value == 0 {
			t.Errorf("%q: source %q, %dp, want %q", name, p.Source.Value, p.Resolution.Value, want)
		}
	}
	// A rip with no size is still an SD rip.
	if p := Parse("Nocturne (2026) [BDRip, Remaster]", Hints{}); p.Source.Value != "bluray" || p.Resolution.Value != 480 {
		t.Errorf("BDRip list: %q %dp", p.Source.Value, p.Resolution.Value)
	}
	if p := Parse("MobLand S02E01 1080p WEB-DL 10-bit", Hints{}); p.Group.Value != "" {
		t.Errorf("group %q", p.Group.Value)
	}
}
