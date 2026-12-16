package mediafiles

import (
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// TestDualNoLanguageNotOriginal: DUAL or MULTi with no language word
// says the release has more than one audio language, so it is not read as
// the original language alone. It gets a warning while the original
// language is acceptable or wanted. A profile that turned the original off
// and does not want it has nothing that confirms a wanted language (#1789). Bare DUAL keeps the warning: original plus English.
func TestDualNoLanguageNotOriginal(t *testing.T) {
	now := time.Now().Add(-48 * time.Hour)
	for _, ok := range []bool{true, false} {
		r := dubRules(0)
		r.Language.OriginalOK = ok
		for _, name := range []string{
			"The.Lantern.Keepers.2021.DUAL.1080p.WEB-DL.DDP5.1.H.265-QUILL",
			"The.Lantern.Keepers.2021.MULTi.1080p.WEB-DL.DDP5.1.H.265-QUILL",
		} {
			v := judgeDub(name, r, now, true, nil)
			want := "warn"
			if !ok && strings.Contains(name, "MULTi") {
				want = "fail"
			}
			found := false
			for _, x := range v.Reasons {
				if x.Rule == "language" && x.Effect == want && strings.HasPrefix(x.Detail, "dual or multi audio") {
					found = true
				}
			}
			if !found || (v.Outcome == "refused") != (want == "fail") {
				t.Fatalf("%s original ok=%v: %s %+v", name, ok, v.Outcome, v.Reasons)
			}
		}
	}
}

// TestMultiNoLanguageOriginalUnknown: with no original language known, a bare
// MULTi still confirms nothing for a profile that wants German only (#1789).
func TestMultiNoLanguageOriginalUnknown(t *testing.T) {
	r := dubRules(0)
	r.Language.OriginalOK = false
	title := library[0]
	title.OriginalLanguage = ""
	name := "The.Lantern.Keepers.2021.MULTi.1080p.WEB-DL.DDP5.1.H.265-QUILL"
	out := time.Now().Add(-48 * time.Hour)
	v := Judge(ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{}), Size: 4 << 30, PublishedAt: out},
		SlotSet{Match: Match{Title: &title, Conf: releasename.Sure, Detail: "test"}, SlotIDs: []int64{1}, RuntimeMinutes: 118, Out: true, OutSince: &out}, r)
	if v.Outcome != "refused" {
		t.Fatalf("got %s %+v", v.Outcome, v.Reasons)
	}
}
