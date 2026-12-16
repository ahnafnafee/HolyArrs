package sources

import (
	"context"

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
	db := s.Store.Read()
	refs := func() ([]mediafiles.EpisodeRef, error) {
		its, err := mediafiles.EpisodesOfTitle(ctx, db, c.ti.ID)
		out := make([]mediafiles.EpisodeRef, len(its))
		for i, it := range its {
			out[i] = mediafiles.RefOf(it)
		}
		return out, err
	}
	order := "aired"
	if c.ti.EpisodeOrder != nil {
		order = *c.ti.EpisodeOrder
	}
	held, err := mediafiles.LeftoverEpisodes(ctx, db, c.ver.ID, order, refs)
	if err != nil || !held[c.it.ID] {
		return "", err
	}
	return "a leftover file in the folder names " + mediafiles.RefOf(c.it).Label() + ": match it to the episode or dismiss it first", nil
}
