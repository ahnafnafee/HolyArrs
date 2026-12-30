package releasename

import (
	"slices"
	"testing"
)

// Names from live movie searches where the tags sit in a last parenthesis
// that ends with " - GROUP".
func TestGroupAfterSpacedHyphenInLastBracket(t *testing.T) {
	for _, c := range []struct {
		name, title, group string
		year, res          int
		source, codec      string
	}{
		{"Spider-Man - Brand New Day (2026) (2160p MA WEB-DL H265 SDR DDP Atmos 5.1 English - HONE).mkv", "Spider-Man - Brand New Day", "HONE", 2026, 2160, "web_dl", "h265"},
		{"Spider-Man - Brand New Day (2026) (2160p MA WEB-DL Hybrid H265 DV HDR DDP Atmos 5.1 English - HONE).mkv", "Spider-Man - Brand New Day", "HONE", 2026, 2160, "web_dl", "h265"},
		{"Spider-Man - Brand New Day (2026) (2160p MA WEB-DL H265 HDR DDP Atmos 5.1 English - HONE).mkv", "Spider-Man - Brand New Day", "HONE", 2026, 2160, "web_dl", "h265"},
		{"Spider-Man - Brand New Day (2026) (1080p MA WEB-DL H265 SDR DDP Atmos 5.1 English - HONE).mkv", "Spider-Man - Brand New Day", "HONE", 2026, 1080, "web_dl", "h265"},
		{"Spider-Man (2002) (2160p DSNP WEB-DL Hybrid H265 DV HDR DDP Atmos 5.1 English - HONE).mkv", "Spider-Man", "HONE", 2002, 2160, "web_dl", "h265"},
		{"Spider-Man (2002) (2160p DSNP WEB-DL Hybrid H265 DV HDR DDP Atmos 5 1 English - HONE)", "Spider-Man", "HONE", 2002, 2160, "web_dl", "h265"},
		{"Ali G Indahouse (2002) (1080p AMZN WEB-DL H265 SDR DDP 5.1 English - GiLG).mkv", "Ali G Indahouse", "GiLG", 2002, 1080, "web_dl", "h265"},
		{"Spider-Man (2002) (1080p BluRay x265 SDR DDP 5.1 English - DarQ).mkv", "Spider-Man", "DarQ", 2002, 1080, "bluray", "h265"},
		// An encoder credited before the group: the last word is the group.
		{"Spider-Man - Brand New Day (2026) (1080p BluRay x265 SDR DDP Atmos 7.1 English - DarQ HONE).mkv", "Spider-Man - Brand New Day", "HONE", 2026, 1080, "bluray", "h265"},
		{"Spider-Man 3 (2007) (2160p UHD BluRay x265 HDR DDP 7.1 English - Weasley HONE).mkv", "Spider-Man 3", "HONE", 2007, 2160, "bluray", "h265"},
		{"Ali G Indahouse (2002) (1080p BluRay x265 SDR DDP 5 1 English - DarQ HONE)", "Ali G Indahouse", "HONE", 2002, 1080, "bluray", "h265"},
		{"Spider-Man (2002) [2160p WEB-DL H265 HDR English - HONE]", "Spider-Man", "HONE", 2002, 2160, "web_dl", "h265"},
	} {
		p := Parse(c.name, Hints{})
		if p.Group.Value != c.group || p.Group.Conf != Sure {
			t.Errorf("%s: group %q (%v), want %q", c.name, p.Group.Value, p.Group.Conf, c.group)
		}
		if p.Title.Value != c.title || p.Year.Value != c.year || p.Resolution.Value != c.res || p.Source.Value != c.source || p.Codec.Value != c.codec {
			t.Errorf("%s: read %q %d %d %q %q, want %q %d %d %q %q", c.name, p.Title.Value, p.Year.Value, p.Resolution.Value, p.Source.Value, p.Codec.Value, c.title, c.year, c.res, c.source, c.codec)
		}
	}
}

// A spaced hyphen in a bracket is only a group when tags come before it.
func TestSpacedHyphenInBracketWithoutTagsIsNoGroup(t *testing.T) {
	for _, name := range []string{
		"Some Movie (Part 1 - Finale) 1080p WEB-DL x264",
		"Some Movie (2020) (Director's Cut - Remastered Edition) 1080p BluRay x264",
		"Some Movie (2020) (1080p - Remastered)",
		"Some Movie (2020) (1080p WEB-DL x265 English - 5.1)",
		"Some Movie (2020) (1080p WEB-DL x265 English - Remastered)",
	} {
		if g := Parse(name, Hints{}).Group; g.Value != "" || g.Conf != Unknown {
			t.Errorf("%s: group %q (%v), want none", name, g.Value, g.Conf)
		}
	}
}

// Editions, languages, subtitle notes and measures after the hyphen are not
// the group, and the edition and languages still read.
func TestNotesAfterSpacedHyphenAreNoGroup(t *testing.T) {
	for _, c := range []struct {
		tail, edition, lang string
	}{
		{"Directors Cut", "Directors Cut", ""},
		{"Director's Cut", "", ""},
		{"Final Cut", "Final Cut", ""},
		{"Extended Cut", "Extended", ""},
		{"Uncut", "Uncut", ""},
		{"Criterion", "Criterion", ""},
		{"Special Edition", "Special Edition", ""},
		{"Collectors Edition", "", ""},
		{"Open Matte", "Open Matte", ""},
		{"Black and White", "", ""},
		{"Dolby Vision", "", ""},
		{"SDR", "", ""},
		{"Hybrid", "", ""},
		{"Hindi", "", "hi"},
		{"Polish", "", "pl"},
		{"CZ", "", "cs"},
		{"EN", "", ""},
		{"Hindi-Tamil", "", ""},
		{"ESub", "", ""},
		{"ESubs", "", ""},
		{"Eng Sub", "", ""},
		{"Dual Audio", "", ""},
		{"Commentary", "", ""},
		{"10 bit", "", ""},
		{"700MB", "", ""},
		{"60fps", "", ""},
		{"6CH", "", ""},
		{"v2", "", ""},
		{"-", "", ""},
		{"Criterion Collection", "Criterion", ""},
		{"IMAX Enhanced", "IMAX", ""},
		{"Extended DarQ", "Extended", ""},
		{"Hindi/English", "", "hi"},
		{"Dual-Audio", "", ""},
		{"Multi-Subs", "", ""},
		{"NLSubs", "", ""},
		{"Subtitled", "", ""},
		{"VOSTFR", "", ""},
		{"OmU", "", ""},
		{"1.4 GB", "", ""},
		{"60 fps", "", ""},
		{"10-bit", "", ""},
	} {
		for _, name := range []string{
			"Some Movie (2020) (1080p BluRay x265 English - " + c.tail + ")",
			"Some Show (2020) S01E02 (1080p BluRay x265 English - " + c.tail + ")",
		} {
			p := Parse(name, Hints{})
			if p.Group.Value != "" || p.Group.Conf != Unknown {
				t.Errorf("%s: group %q (%v), want none", name, p.Group.Value, p.Group.Conf)
			}
			if c.edition != "" && !slices.Contains(p.Edition, c.edition) {
				t.Errorf("%s: edition %v, want %s", name, p.Edition, c.edition)
			}
			if c.lang != "" && !slices.Contains(p.Languages, c.lang) {
				t.Errorf("%s: languages %v, want %s", name, p.Languages, c.lang)
			}
		}
	}
	// Groups whose names hold such a word stay groups.
	for _, g := range []string{"ViSiON", "CutThroat", "D-Z0N3", "126811x"} {
		if p := Parse("Some Movie (2020) (1080p BluRay x265 English - "+g+")", Hints{}); p.Group.Value != g {
			t.Errorf("%s: group %q", g, p.Group.Value)
		}
	}
	// A second hyphen before the group keeps the tags between the two.
	p := Parse("Some Movie (2020) (2160p WEB-DL H265 English - Extended HDR - HONE)", Hints{})
	if p.Group.Value != "HONE" || !slices.Contains(p.Edition, "Extended") || !slices.Contains(p.HDR.Value, "hdr10") {
		t.Errorf("two hyphens: group %q, edition %v, HDR %v", p.Group.Value, p.Edition, p.HDR.Value)
	}
}
