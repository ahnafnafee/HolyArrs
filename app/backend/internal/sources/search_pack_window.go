package sources

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// nextFewSlots goes through what a missing search with f can list of the shows
// that take season packs a few episodes at a time. few holds their Versions:
// their episodes are searched one by one, the next wanted ones of a season
// first. later lists the Slots that wait for those, or for a pack that still
// brings them, so they take no places from titles that can be searched.
// Upgrades never wait. A show that cannot be read is listed like any other:
// its own search says what is wrong (see givesTurn).
func (s *Searcher) nextFewSlots(ctx context.Context, db *sql.DB, f missingFilter, shows bool, held []int64) (few map[int64]bool, later []int64, err error) {
	slots, err := packWindowSlots(ctx, db, f, shows, held)
	if err != nil || len(slots) == 0 {
		return nil, nil, err
	}
	coming, err := packComingSlots(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	few = map[int64]bool{}
	windows := map[int64]int{}
	wanted := map[seasonKey]int{}
	for _, sl := range slots {
		window, ok := windows[sl.title]
		if !ok {
			var ti mediafiles.Title
			if mediafiles.LoadTitle(ctx, db, sl.title, &ti) == nil {
				window = s.packWindow(ctx, ti)
			}
			windows[sl.title] = window
		}
		if window == 0 {
			continue
		}
		few[sl.ver] = true
		if sl.state != mediafiles.SlotWanted {
			continue
		}
		k := seasonKey{sl.part, sl.ver}
		if wanted[k]++; wanted[k] > window || coming[sl.id] {
			later = append(later, sl.id)
		}
	}
	return few, later, nil
}
