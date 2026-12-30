package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A 1440p copy is judged as a 1080p one, by resolution traits too: a Release of
// either size never replaces a copy of the other or of its own for its size alone.
func TestSizesBetweenTheClassesTakeNoTurns(t *testing.T) {
	t.Cleanup(func() { SetOwnTraits(nil) })
	for _, spec := range []OwnSpec{{Value: "480"}, {Value: "480", Negate: true}, {Value: "1080"}, {Value: "1080", Negate: true}, {Value: "2160"}, {Value: "2160", Negate: true}} {
		spec.Name, spec.Kind = "size", "resolution"
		SetOwnTraits([]OwnTrait{{Meta: database.Meta{ID: 1}, Name: "size", Source: "import", Specs: []OwnSpec{spec}}})
		for _, points := range []int{100, -100} {
			rules := PickRulesBody{GoodEnoughAt: "2160p_remux", UpgradeMinPoints: 1, Traits: []TraitPoints{{Trait: OwnTraitKey(1), Points: points}}}
			for _, s := range Ladder {
				rules.Steps = append(rules.Steps, Step{Quality: s, Allowed: true})
			}
			for _, c := range []struct {
				copy, class, release string
				w, h                 int
			}{{"1440p", "1080p", "1440p", 2560, 1440}, {"1440p", "1080p", "1080p", 2560, 1440}, {"1080p", "1080p", "1440p", 1920, 1080}, {"1080p", "1080p", "1080p", 1920, 1080},
				{"4320p", "2160p", "4320p", 7680, 4320}, {"4320p", "2160p", "2160p", 7680, 4320}, {"2160p", "2160p", "4320p", 3840, 2160},
				{"540p", "480p", "540p", 960, 540}, {"540p", "480p", "480p", 960, 540}, {"480p", "480p", "540p", 640, 480}} {
				mine, other := "Dune.2024."+c.copy+".WEB-DL.H264-AAA", "Dune.2024."+c.release+".WEB-DL.H264-BBB"
				info := map[string]any{"resolution": c.class, "width": c.w, "height": c.h, "video_codec": "h264", "torrent_name": mine}
				cur := CurrentOfOwnedFile(File{MediaInfo: info}, mine, Version{}, Title{}, rules)
				if Gains(ReleaseFacts{Name: other, Parse: releasename.Parse(other, releasename.Hints{})}, rules, &cur) {
					t.Errorf("%+v %d points: a %s Release beats a %s copy", spec, points, c.release, c.copy)
				}
			}
		}
	}
}
