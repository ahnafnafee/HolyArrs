package sources

import (
	"context"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1717: a season search matches a season written number first in Czech, and
// picking it by hand fills that season.
func TestChoose_CzechSeasonName(t *testing.T) {
	for _, name := range []string{
		"Copper Valley - 1 série [1080p]",
		"Copper Valley 1. série (CZ/EN)[1080p]",
		"Copper Valley - 1-2 série (CZ/EN)[1080p]",
	} {
		ts := &tvServer{answer: func(url.Values) []string { return []string{name} }}
		f := seedShow(t, ts.start(t), nil)
		setSetting(t, f.fixture, SettingMultiSeason, "true")
		sr := &Searcher{Store: f.s}
		runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": false, "by_hand": true})
		rel := relByName(t, f.fixture, name)
		if len(rel.MatchedSlotIDs) == 0 {
			t.Errorf("%s matched no episode", name)
			continue
		}
		// Forced: the fixture does not want Czech audio.
		if _, err := sr.Choose(context.Background(), rel.ID, 0, true, domain.System); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
			if st := f.state(t, l); st != mediafiles.SlotChosen {
				t.Errorf("%s: %s is %s", name, l, st)
			}
		}
	}
}
