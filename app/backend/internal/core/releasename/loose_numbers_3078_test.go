package releasename

import (
	"slices"
	"testing"
)

func TestNamesReadLoosely3078(t *testing.T) {
	for name, want := range map[string]struct {
		title string
		kind  string
		eps   []int // episodes, or running numbers
	}{
		"[REVO] Rurouni Kenshin - Tsuioku-Hen - Act 2 [1080p,FLAC]":                                                     {"Rurouni Kenshin - Tsuioku-Hen", KindEpisode, []int{2}},
		"[HACK-JOB].Rurouni.Kenshin.-.Tsuioku-Hen.-.Act.3.[1080p][x264.DTS][05E67E80]":                                  {"Rurouni Kenshin - Tsuioku-Hen", KindEpisode, []int{3}},
		"[Grp] Show - Act 2 - 05 [1080p]":                                                                               {"Show - Act 2", KindAbsolute, []int{5}},
		"[Techmod] Tales Of Eternia - 13 - The Departure [684094B4]":                                                    {"Tales Of Eternia", KindAbsolute, []int{13}},
		"[Techmod].Tales.Of.Eternia-13-The.Departure.[684094B4]":                                                        {"Tales Of Eternia", KindAbsolute, []int{13}},
		"[1/8] \"[Tsundere] Tales of Symphonia ~ Tethe'alla Arc - 02 [BDRip h264 1920x1080 10bit FLAC][D76334CE].mkv\"": {"Tales of Symphonia ~ Tethe'alla Arc", KindAbsolute, []int{2}},
		"[A-SD] Tales of Eternia [1/6] - \"Tales of Eternia - 12 - Wedge of punishment - (7c471d57) [A-SD].avi\"":       {"Tales of Eternia", KindAbsolute, []int{12}},
	} {
		p := Parse(name, Hints{Show: true})
		if p.Show == nil {
			t.Errorf("%s: no show numbers, title %q", name, p.Title.Value)
			continue
		}
		if got := slices.Concat(p.Show.Episodes, p.Show.Absolute); p.Kind.Value != want.kind || CleanName(p.Title.Value) != CleanName(want.title) || !slices.Equal(got, want.eps) || p.Original != name {
			t.Errorf("%s: %s %q %v, want %s %q %v", name, p.Kind.Value, p.Title.Value, got, want.kind, want.title, want.eps)
		}
	}
	// Names that must stay as they were.
	for _, name := range []string{"Sister Act 2 1993 1080p BluRay x264-GRP", "[Grp] Sister Act 2 [1080p]", "Show - Act 2 1080p WEB-GRP", "[G].Ben-10-Alien.Force.S01E03.[1080p]",
		"[Grp].Show.Name.[BD][1080p][x265-10-bit][FLAC]", "[Grp].Show.Name.Hi-10-bit.[1080p]", "[Grp].Show.01-10-Batch.[1080p]", "[Grp].Show.Name.2019-10-Oct.[1080p]", "[Grp] Show - Act 2 (1993) [1080p]",
		"[Grp].Show.OVA-10-The.End.[1080p]", "[Grp].Show.NCOP-10-The.End.[1080p]", "[Grp].Show.ED-10-The.End.[1080p]", "[Grp].Show.Second.Season-10-The.End.[1080p]", "[Grp].Show.II-10-The.End.[1080p]", "[Grp] Show 2nd Season - Act 2 [1080p]"} {
		if p := Parse(name, Hints{Show: true}); p.Show != nil && (slices.Equal(p.Show.Episodes, []int{2}) || slices.Contains(p.Show.Absolute, 10)) {
			t.Errorf("%s: read as %+v", name, *p.Show)
		}
	}
	for _, name := range []string{
		"[1/8] \"abc123.par2\"", "Show S02 1080p WEB-GRP [1/8] \"Show.S02E01.mkv\"", "Show 2019 [1/8] \"a8f3.mkv\"", "He said \"Go.mkv\"", "[1/8] \"a.mkv\" \"b.mkv\"",
		"[Grp] Show Second Season [01/13] - \"[Grp] Show - 01 [1080p].mkv\"", "[Grp] Working II [01/13] - \"[Grp] Working - 01 [1080p].mkv\"", "[1/8] \"Big.Movie.2020.1080p.WEB.x264-GRP.mkv\".exe",
	} {
		if f, ok := QuotedFile(name); ok {
			t.Errorf("%s: took the quoted %q", name, f)
		}
	}
}
