package mediafiles

import (
	"testing"
	"time"
)

// TestGermanSubsNotGermanAudio1242: German "Subbed", "Subtitled" and OmU names
// carry the original audio, so a German-only rule refuses them, while a
// real German release is still taken (#1242).
func TestGermanSubsNotGermanAudio1242(t *testing.T) {
	const k = "The.Lantern.Keepers.2021."
	deOnly := GoodEveryday()
	deOnly.Language = LanguageRule{Wanted: []string{"de"}}
	enOK := GoodEveryday()
	enOK.Language = LanguageRule{Wanted: []string{"en"}}
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, c := range []struct {
		rel     string
		rules   PickRulesBody
		outcome string
	}{
		{k + "German.Subbed.1080p.WEB.H264-GRP", deOnly, "refused"},
		{k + "German.Subtitled.1080p.WEB.H264-GRP", deOnly, "refused"},
		{k + "OmU.German.1080p.WEB.H264-GRP", deOnly, "refused"},
		{k + "German.1080p.WEB.H264-GRP", deOnly, "chosen"},
		{k + "German.DL.1080p.WEB.H264-GRP", deOnly, "chosen"},
		{k + "OmU.German.1080p.WEB.H264-GRP", enOK, "chosen"},
	} {
		if v := judgeDub(c.rel, c.rules, old, false, nil); v.Outcome != c.outcome {
			t.Errorf("%s: outcome %s, want %s: %+v", c.rel, v.Outcome, c.outcome, v.Reasons)
		}
	}
}
