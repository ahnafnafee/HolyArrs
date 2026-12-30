package sources

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// pickWithPartnersTx marks rel chosen for the Slot and its partners. It returns
// all of them when there are partners, and nil for the Slot alone.
func pickWithPartnersTx(ctx context.Context, tx *sql.Tx, kind string, rel domain.Release, slotID int64, by domain.Actor) ([]int64, error) {
	more, err := partnersTx(ctx, tx, kind, rel, slotID, by)
	if err != nil {
		return nil, err
	}
	all := append([]int64{slotID}, more...)
	if err := pickReleaseTx(tx, rel.ID, "chosen", nil, all, by); err != nil || len(more) == 0 {
		return nil, err
	}
	return all, nil
}

// partnersTx takes the other episodes a double picked for one episode holds
// along with the pick, as a season pick does, so they are not searched and
// downloaded a second time meanwhile. Only an episode the Release matched or is
// held for, that its name clearly lists and that has no copy and no work in flight goes along.
// The import settles the others once the file is there.
func partnersTx(ctx context.Context, tx *sql.Tx, kind string, rel domain.Release, slotID int64, by domain.Actor) ([]int64, error) {
	if kind != "show" || !slices.Contains(rel.MatchedSlotIDs, slotID) || !importer.ListsEpisodes(rel.Name, releasename.Parse(rel.Name, releasename.Hints{Size: rel.Size, Show: true})) {
		return nil, nil
	}
	var own mediafiles.Slot
	if err := database.Get(ctx, tx, "slots", slotID, &own); err != nil {
		return nil, err
	}
	// A search for one episode does not list the other one while that waits on
	// this same Release.
	held, err := mediafiles.SlotsHeldBy(tx, rel.ID)
	if err != nil {
		return nil, err
	}
	ids := slices.Clone(rel.MatchedSlotIDs)
	for _, h := range held {
		if !slices.Contains(ids, h.ID) {
			ids = append(ids, h.ID)
		}
	}
	var took []int64
	for _, id := range ids {
		if id == slotID || TurnedDownFor(rel, id) || policyRefusedFor(rel.Verdict, id) != "" {
			continue
		}
		var sl mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", id, &sl); errors.Is(err, database.ErrNotFound) {
			continue // the episode left the show since the search
		} else if err != nil {
			return nil, err
		}
		if sl.VersionID != own.VersionID || sl.FileID != nil || sl.State != mediafiles.SlotWanted && sl.State != mediafiles.SlotHeld {
			continue
		}
		if err := passOverHeldTx(tx, id, rel.ID, by); err != nil {
			return nil, err
		}
		if err := moveSlotTx(tx, id, mediafiles.SlotChosen, "chosen by hand: "+rel.Name, by, rel.ID); err != nil {
			return nil, err
		}
		took = append(took, id)
	}
	return took, nil
}

// tellChosen records and publishes a pick by hand for each Slot it went to.
func (s *Searcher) tellChosen(ctx context.Context, by domain.Actor, titleID int64, ch Choice, name string, data map[string]any) {
	ids := []int64{ch.SlotID}
	if len(ch.SlotIDs) > 0 {
		ids, data["slot_ids"] = ch.SlotIDs, ch.SlotIDs
	}
	for _, id := range ids {
		s.addEvent(ctx, by, nil, titleID, id, EventChosenByHand, "Chosen by hand: "+name, data)
		s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotChosen, "reason": "chosen by hand: " + name})
	}
}
