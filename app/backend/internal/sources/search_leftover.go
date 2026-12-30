package sources

import (
	"context"
	"database/sql"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// leftoverHolds says, for an episode with no file, that a leftover file in
// its Version's folder names it ("" when none does): an automatic search
// then leaves it alone, so no second copy lands beside a file that may be
// that episode. A person's own search still runs.
func (s *Searcher) leftoverHolds(ctx context.Context, c slotCtx) (string, error) {
	if c.ti.Kind != "show" || c.it.Kind != "episode" || c.sl.FileID != nil {
		return "", nil
	}
	order := "aired"
	if c.ti.EpisodeOrder != nil {
		order = *c.ti.EpisodeOrder
	}
	held, err := leftoverItems(ctx, s.Store.Read(), c.ver.ID, c.ti.ID, order)
	if err != nil || !held[c.it.ID] {
		return "", err
	}
	return "a leftover file in the folder names " + mediafiles.RefOf(c.it).Label() + ": match it to the episode or dismiss it first", nil
}

// leftoverItems lists the episodes of a show's Version that a leftover file
// in its folder may be. The episodes are read only once a leftover needs them.
func leftoverItems(ctx context.Context, db database.Lister, verID, titleID int64, order string) (map[int64]bool, error) {
	refs := func() ([]mediafiles.EpisodeRef, error) {
		its, err := mediafiles.EpisodesOfTitle(ctx, db, titleID)
		out := make([]mediafiles.EpisodeRef, len(its))
		for i, it := range its {
			out[i] = mediafiles.RefOf(it)
		}
		return out, err
	}
	return mediafiles.LeftoverEpisodes(ctx, db, verID, order, refs)
}

// leftoverHeldSlots lists the empty episode Slots that a leftover file in
// their Version's folder may be, among the ones a missing search with f looks
// at. Only Versions with such a Slot and a leftover file are read. One that
// cannot be read holds nothing: its own search says what is wrong (see givesTurn).
func leftoverHeldSlots(ctx context.Context, db *sql.DB, f missingFilter) ([]int64, error) {
	if f.Only != "" && f.Only != "show" {
		return nil, nil
	}
	shows, err := mediafiles.ShowsWithLeftovers(ctx, db, append(slices.Clone(f.States), string(mediafiles.SlotHeld)), f.TitleID, f.Folder)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, v := range shows {
		may, err := leftoverItems(ctx, db, v.VersionID, v.TitleID, v.Order)
		var slots []mediafiles.Slot
		if err == nil && len(may) > 0 {
			slots, err = mediafiles.VersionSlotsOfTitle(ctx, db, v.VersionID, v.TitleID)
		}
		if err != nil {
			continue
		}
		for _, sl := range slots {
			if sl.FileID == nil && may[sl.ItemID] {
				out = append(out, sl.ID)
			}
		}
	}
	return out, nil
}
