package mediafiles

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A wanted language still wins when its only copy has Audio Description.
func TestLanguageWaitBeatsAudioDescription(t *testing.T) {
	en := "The.Lantern.Keepers.2021.2160p.WEB-DL.DDP5.1.H.265-QUILL"
	de := "The.Lantern.Keepers.2021.German.DL.1080p.WEB-DL.AD.DDP5.1.H.265-QUILL"
	r := dubRules(7)
	r.Steps[stepIndex(r, "2160p_web")].Allowed = true
	out := time.Now().Add(-30 * 24 * time.Hour)
	var rels []ReleaseFacts
	var vs []Verdict
	for _, n := range []string{en, de} {
		rels = append(rels, ReleaseFacts{Name: n, Parse: releasename.Parse(n, releasename.Hints{}), Size: 4 << 30, PublishedAt: out})
		vs = append(vs, judgeDub(n, r, out, false, nil))
	}
	Rank(rels, vs, r)
	if !rels[1].Parse.Has("audio_description") || vs[1].Rank != 1 {
		t.Fatalf("German Audio Description copy should rank first: %+v / %+v", vs[0], vs[1])
	}
}
