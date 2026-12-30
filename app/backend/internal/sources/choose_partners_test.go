package sources

import (
	"context"
	"database/sql"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A double picked by hand for one episode is on its way for both, so the
// other one is not searched and downloaded a second time meanwhile. A pack
// picked for one episode, and an episode that is busy, stay as they were.
func TestChoose_DoubleForOneEpisodeTakesItsPartner(t *testing.T) {
	const double, pack = "Copper.Valley.S01E01E02.720p.HDTV.x264-OXBOW", "Copper.Valley.S01.720p.HDTV.x264-OXBOW"
	const held = "state = 'held', held_release_id = (SELECT max(id) FROM releases)"
	for what, c := range map[string]struct {
		name  string
		set   string // S01E02 before the pick
		match string // the episodes the search listed, when not all
		taken bool
	}{
		"wanted":                   {name: double, taken: true},
		"waits out its delay":      {name: double, set: held, taken: true},
		"waited before the search": {name: double, set: held, match: "S01E01", taken: true},
		"left the show since":      {name: double, match: "S01E01 gone"},
		"picked for another one":   {name: double, match: "S01E02 S01E03"},
		"downloading":              {name: double, set: "state = 'downloading'"},
		"removed":                  {name: double, set: "state = 'removed'"},
		"needs a decision":         {name: double, set: "state = 'needs_a_decision'"},
		"a pack":                   {name: pack},
		"a number of the name":     {name: "Copper.Valley.S01E01-2.Days.720p.HDTV.x264-OXBOW"},
		"a single, nothing listed": {name: "Copper.Valley.S01E01.720p.HDTV.x264-OXBOW"},
	} {
		t.Run(what, func(t *testing.T) {
			ts := &tvServer{answer: func(url.Values) []string { return []string{c.name} }}
			f := seedShow(t, ts.start(t), nil)
			ctx := context.Background()
			var grabs []int64
			sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, slotID, _ int64) { grabs = append(grabs, slotID) }}
			runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": false, "by_hand": true})
			rel := relByName(t, f.fixture, c.name)
			first, second := f.slots["S01E01"], f.slots["S01E02"]
			if c.set != "" {
				if err := f.s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE slots SET "+c.set+" WHERE id = ?", second)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if c.match != "" {
				ids := []int64{}
				for _, l := range strings.Fields(c.match) {
					ids = append(ids, f.slots[l]) // 0 for one that is gone
				}
				if err := f.s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE releases SET matched_slot_ids = ? WHERE id = ?", jsonText(ids), rel.ID)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			before, third := f.state(t, "S01E02"), f.state(t, "S01E03")
			ch, err := sr.Choose(ctx, rel.ID, first, true, domain.System)
			if err != nil || !slices.Equal(grabs, []int64{first}) {
				t.Fatalf("choose: %+v %v, sent %v", ch, err, grabs)
			}
			want, ids := before, []int64(nil)
			if c.taken {
				want, ids = mediafiles.SlotChosen, []int64{first, second}
			}
			if got := f.state(t, "S01E02"); f.state(t, "S01E01") != mediafiles.SlotChosen || got != want || f.state(t, "S01E03") != third {
				t.Errorf("S01E01 is %s, S01E02 %s, want %s", f.state(t, "S01E01"), got, want)
			}
			if !slices.Equal(ch.SlotIDs, ids) || !slices.Equal(PickSlots(relByName(t, f.fixture, c.name)), ids) {
				t.Errorf("told of %v, the pick lists %v, want %v", ch.SlotIDs, PickSlots(relByName(t, f.fixture, c.name)), ids)
			}
		})
	}
}
