package mediafiles

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A "Dubbed" name with no language word is not the original language (#2843).
func TestDubbedIsNotOriginal(t *testing.T) {
	out := time.Now().Add(-48 * time.Hour)
	judge := func(name, original string, wanted []string, synced bool) Verdict {
		title := library[0]
		title.OriginalLanguage = original
		r := dubRules(0)
		r.Language.Wanted = wanted
		if synced {
			r.Synced = &SyncedProfile{From: "import", App: "sonarr"}
		}
		p := releasename.Parse(name, releasename.Hints{})
		return Judge(ReleaseFacts{Name: name, Parse: p, Size: 4 << 30, PublishedAt: out},
			SlotSet{Match: Match{Title: &title, Conf: releasename.Sure, Detail: "test"}, SlotIDs: []int64{1}, RuntimeMinutes: 118, Out: true, OutSince: &out}, r)
	}
	const tail = ".1080p.WEB-DL.DDP5.1.H.265-QUILL"
	for _, c := range []struct {
		name, original string
		wanted         []string
		synced         bool
		refused        bool
	}{
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "ja", nil, false, true},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "ja", []string{"ja"}, false, true},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "ja", nil, true, true},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "ja", []string{"en"}, false, false},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "ja", []string{"fr", "ja"}, false, false},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "en", nil, false, false},
		{"The.Lantern.Keepers.2021.Dubbed" + tail, "", nil, false, false},
		{"The.Lantern.Keepers.2021.Dubbed.Multi-Subs" + tail, "ja", nil, false, true},
		{"The.Lantern.Keepers.2021.MULTi.Dubbed" + tail, "ja", nil, false, false},
		{"The.Lantern.Keepers.2021.DUAL.Dubbed" + tail, "ja", nil, false, false},
		{"The.Lantern.Keepers.2021" + tail, "ja", nil, false, false},
		{"The.Lantern.Keepers.2021.English.Dubbed" + tail, "ja", []string{"en"}, false, false},
	} {
		// The language reason alone: the Standard points also mark dubs down.
		v := judge(c.name, c.original, c.wanted, c.synced)
		if slices.ContainsFunc(v.Reasons, func(r Reason) bool { return r.Rule == "language" && r.Effect == "fail" }) != c.refused {
			t.Errorf("%s original %q wanted %v synced %v: %s %+v", c.name, c.original, c.wanted, c.synced, v.Outcome, v.Reasons)
		}
	}
}

// A "Dubbed" name the rules refused before stays refused: with the original
// turned off and French wanted, the dub named by no language is not let in.
func TestDubbedNeverLooser(t *testing.T) {
	title := library[0]
	title.OriginalLanguage = "ja"
	r := dubRules(0)
	r.Language = LanguageRule{Wanted: []string{"fr"}}
	name := "The.Lantern.Keepers.2021.Dubbed.1080p.WEB-DL-GRP"
	out := time.Now().Add(-48 * time.Hour)
	v := Judge(ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{}), Size: 4 << 30, PublishedAt: out},
		SlotSet{Match: Match{Title: &title, Conf: releasename.Sure, Detail: "test"}, SlotIDs: []int64{1}, RuntimeMinutes: 118, Out: true, OutSince: &out}, r)
	if !slices.ContainsFunc(v.Reasons, func(x Reason) bool { return x.Rule == "language" && x.Effect == "fail" }) {
		t.Fatalf("%+v", v.Reasons)
	}
}

// A "Dubbed" name shows no original audio, so it neither meets a wanted
// original nor replaces a file for lacking it.
func TestDubbedShowsNoOriginal(t *testing.T) {
	r := LanguageRule{Wanted: []string{"ja", "fr"}}
	for name, want := range map[string]bool{
		"The.Lantern.Keepers.2021.Dubbed.1080p.WEB-DL-GRP":            false,
		"The.Lantern.Keepers.2021.Dubbed.Multi-Subs.1080p.WEB-DL-GRP": false,
		"The.Lantern.Keepers.2021.1080p.WEB-DL-GRP":                   true,
		"The.Lantern.Keepers.2021.DUAL.Dubbed.1080p.WEB-DL-GRP":       true,
		"The.Lantern.Keepers.2021.FRENCH.Dubbed.1080p.WEB-DL-GRP":     true,
	} {
		if got := r.NameShows(releasename.Parse(name, releasename.Hints{}), "ja"); got != want {
			t.Errorf("%s: shows %v", name, got)
		}
	}
}
