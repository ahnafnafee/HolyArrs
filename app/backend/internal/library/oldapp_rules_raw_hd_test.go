package library

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Raw-HD is 1080i TV, so it takes the 1080p TV step as release names of it do,
// not the SD one; a profile allowing it does not allow SD TV with it.
func TestOldProfileRawHDIsAHDTVStep(t *testing.T) {
	if got := QualityStep("Raw-HD"); got != "1080p_tv" {
		t.Fatalf("Raw-HD is step %q, want 1080p_tv", got)
	}
	body, _ := OldProfileRules(OldProfile{Qualities: []string{"HDTV-720p", "HDTV-1080p", "Raw-HD"}, CutoffQualities: []string{"HDTV-1080p"},
		UpgradeAllowed: true, MinUpgradeScore: 1})
	for _, s := range body.Steps {
		if s.Quality == "sd_tv" && s.Allowed {
			t.Error("SD TV is allowed because Raw-HD is")
		}
	}
	body.Synced = &mediafiles.SyncedProfile{From: "import"}
	if !mediafiles.ReachesGoodEnough("Show.S01E01.1080i.HDTV.MPEG2-GRP", body) {
		t.Error("a Raw-HD file at an HDTV-1080p cutoff is not good enough")
	}
}

// Raw-HD has no largest size in the old apps' tables; the steps for SD TV and
// 1080p TV keep the limits of their own rows.
func TestOldSizeLimitsLeaveRawHDOut(t *testing.T) {
	for _, title := range []string{"Raw-HD", "RawHD"} { // the title can be edited there
		got := OldSizeLimits([]OldQualitySize{{Quality: "SDTV", Min: 2, Max: 100}, {Quality: title, Min: 4}, {Quality: "HDTV-1080p", Min: 4, Max: 125}})
		for step, want := range map[string]int64{"sd_tv": 100, "1080p_tv": 125} {
			if l := got[step]; l.Max != want<<20 {
				t.Errorf("%s, %s: largest %d MB a minute, want %d", title, step, l.Max>>20, want)
			}
		}
	}
}

// HDTV-2160p and WEB-DL 2160p share a step here. A profile that stops at
// HDTV-2160p still takes better points on every step until its score is
// reached, as the old apps do.
func TestOldProfileHDTV2160CutoffKeepsScoreUpgrades(t *testing.T) {
	body, _ := OldProfileRules(OldProfile{Qualities: []string{"WEBDL-1080p", "HDTV-2160p", "WEBDL-2160p", "Bluray-2160p"},
		CutoffQualities: []string{"HDTV-2160p"}, UpgradeAllowed: true, CutoffScore: 14500, MinUpgradeScore: 1})
	body.Synced = &mediafiles.SyncedProfile{From: "import", App: "sonarr"}
	body.Traits = []mediafiles.TraitPoints{{Trait: "hevc", Points: 5000}}
	for _, q := range []string{"1080p.WEB-DL", "2160p.HDTV", "2160p.WEB-DL", "2160p.BluRay"} {
		cur := mediafiles.CurrentOf("Show.S01E01."+q+".H264-A", 0, time.Time{}, body)
		rel := "Show.S01E01." + q + ".H265-B"
		if !mediafiles.Gains(mediafiles.ReleaseFacts{Name: rel, Parse: releasename.Parse(rel, releasename.Hints{})}, body, &cur) {
			t.Errorf("%s: 5000 points over 0 is not taken below a score of 14500", q)
		}
	}
}
