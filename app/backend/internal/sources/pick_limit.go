package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Source's picks limit. A Release it holds back waits (a timed hold) until the
// oldest pick in the window is old enough, and the count is read again inside the
// write that chooses a Release, so two searches can't both take the last pick.

// limitRule marks a verdict or hold made for a Source's picks limit.
const limitRule = "source_limit"

// limitWindow is the time the Source's picks are counted over; without one, a day.
func limitWindow(src domain.Source) time.Duration {
	if w := time.Duration(src.Limits.WindowSeconds) * time.Second; w > 0 {
		return w
	}
	return 24 * time.Hour
}

// windowWords writes a window as 24h, 90m or 45s.
func windowWords(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", d/time.Minute)
	}
	return fmt.Sprintf("%ds", d/time.Second)
}

// sourceFullError says a Source has no pick left until the given time.
type sourceFullError struct {
	why   string
	until time.Time
}

func (e *sourceFullError) Error() string { return e.why }

// sourceFull is the sourceFullError in err, or nil.
func sourceFull(err error) *sourceFullError {
	var full *sourceFullError
	if errors.As(err, &full) {
		return full
	}
	return nil
}

// limitReached reports whether the Source has no pick left, counting picked ones
// not saved yet. A nil error means there is room, or the count could not be read.
func limitReached(ctx context.Context, q database.Querier, src domain.Source, now time.Time, picked int) *sourceFullError {
	limit := src.Limits.GrabsPerWindow
	if limit <= 0 {
		return nil
	}
	window := limitWindow(src)
	since := database.FormatTime(now.Add(-window))
	stored, err := picksSince(ctx, q, src.ID, since)
	n := stored + picked
	if err != nil || n < limit {
		return nil
	}
	// Room comes back when enough of the oldest picks leave the window.
	until := now.Add(window)
	if k := n - limit; k < stored {
		if t, err := pickAt(ctx, q, src.ID, since, k); err == nil {
			until = t.Add(window)
		}
	}
	// A second's margin, so the pick is really out of the window when the wait ends.
	return &sourceFullError{until: until.Add(time.Second).UTC(),
		why: fmt.Sprintf("Indexer %s"+mediafiles.LimitWords+"%d of %d in the last %s", src.Name, n, limit, windowWords(window))}
}

// counted reports whether the Release is one of its Source's picks in the window
// already, so another Slot taking the same Release adds none.
func counted(ctx context.Context, q database.Querier, src domain.Source, releaseID int64, now time.Time) bool {
	if releaseID == 0 {
		return false
	}
	yes, err := pickedSince(ctx, q, releaseID, database.FormatTime(now.Add(-limitWindow(src))))
	return err == nil && yes
}

// onlyWaiting reports whether no pick can be sent before its Source has room.
func onlyWaiting(picks []showPick, vs []mediafiles.Verdict) bool {
	return !slices.ContainsFunc(picks, func(p showPick) bool { return limitWhy(vs[p.idx]) == "" })
}

// grabRoomTx refuses to choose a Release whose Source has no pick left, unless
// the Release is counted already.
func grabRoomTx(ctx context.Context, tx *sql.Tx, releaseID int64) error {
	var src domain.Source
	sourceID, err := releaseSource(ctx, tx, releaseID)
	if err != nil || database.Get(ctx, tx, "sources", sourceID, &src) != nil {
		return nil // a Release whose Source is gone has no limit
	}
	now := time.Now().UTC()
	if full := limitReached(ctx, tx, src, now, 0); full != nil && !counted(ctx, tx, src, releaseID, now) {
		return full
	}
	return nil
}

// holdForLimit marks a verdict as waiting for room in its Source's limit. A wait
// it has for another reason comes first: the limit is read again when that ends.
func holdForLimit(v *mediafiles.Verdict, full *sourceFullError, now time.Time) {
	v.Outcome = "held"
	if v.PolicyHold || v.HoldUntil != nil && now.Before(*v.HoldUntil) {
		return
	}
	v.HoldUntil = &full.until
	v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "wait", Rule: limitRule, Effect: "hold", Detail: full.why})
}

// limitWhy is the picks limit a verdict waits for, or "".
func limitWhy(v mediafiles.Verdict) string {
	for _, r := range slices.Backward(v.Reasons) {
		if r.Rule == limitRule && r.Effect == "hold" {
			return r.Detail
		}
	}
	return ""
}

// sentLater reports whether a Release can't be sent before the given time: a
// release policy holds it, its own wait lasts longer, or it stalls. It does not
// take the place of a better one that only waits for room until then.
func sentLater(v mediafiles.Verdict, until, now time.Time) bool {
	return v.PolicyHold || givesWay(v, now) || v.HoldUntil != nil && until.Before(*v.HoldUntil)
}

// holdingWhy is what a Slot held for the verdict's Release says.
func holdingWhy(name string, v mediafiles.Verdict) string {
	if why := limitWhy(v); why != "" {
		return why
	}
	return "holding " + name
}

// heldData is the data of a release_held Event, with the limit when that holds it.
func heldData(releaseID int64, v mediafiles.Verdict) map[string]any {
	data := map[string]any{"release_id": releaseID}
	if why := limitWhy(v); why != "" {
		data["reason"] = why
	}
	return data
}

// lostToLimit reports whether the Release was passed over because its Source is
// full and another one took a Slot of it.
func lostToLimit(v mediafiles.Verdict) bool {
	n := len(v.Reasons)
	return v.Outcome == "passed_over" && n > 0 && v.Reasons[n-1].Rule == limitRule
}

// unlessFollowed takes back a winner that would only make the Slot wait for a
// Source's limit while the Slot still has a Download of its own (a card to
// decide on, a stalled torrent). Waiting would hide that Download: its files
// could be cleaned up or never imported, with nothing sent in its place.
func (s *Searcher) unlessFollowed(ctx context.Context, slotID int64, vs []mediafiles.Verdict, winner int) int {
	if winner < 0 || limitWhy(vs[winner]) == "" || !s.followsDownload(ctx, append([]int64{slotID}, vs[winner].SlotIDs...)) {
		return winner
	}
	passOverForLimit(&vs[winner], limitWhy(vs[winner]))
	return -1
}

// followsDownload reports whether one of the Slots still waits on a Download of its own.
func (s *Searcher) followsDownload(ctx context.Context, slotIDs []int64) bool {
	yes, err := anySlotFollows(ctx, s.Store.Read(), slotIDs)
	return err != nil || yes // when in doubt the Download's files come first
}

// passOverForLimit marks a verdict as passed over because its Source is full.
func passOverForLimit(v *mediafiles.Verdict, why string) {
	v.Outcome, v.HoldUntil = "passed_over", nil
	v.Reasons = slices.DeleteFunc(slices.Clone(v.Reasons), func(r mediafiles.Reason) bool { return r.Rule == limitRule })
	v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "rank", Rule: limitRule, Effect: "rank", Detail: why})
}

// sayLimit puts the limit as the reason of the Slots held for it and into the
// Release's verdict. It reports whether the Release did not say it yet.
func (s *Searcher) sayLimit(ctx context.Context, slotIDs []int64, releaseID int64, why string, by domain.Actor) (first bool, err error) {
	reason, _ := json.Marshal(mediafiles.Reason{Step: "wait", Rule: limitRule, Effect: "hold", Detail: why})
	err = s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		for _, id := range slotIDs {
			if st, err := slotStateTx(tx, id); err != nil || st != mediafiles.SlotHeld {
				continue // a person chose for it meanwhile
			}
			if err := mediafiles.SetSlotReasonTx(tx, id, why, by); err != nil {
				return err
			}
			// Still tied to a Download that is over, the missing search would leave it out.
			if err := forgetEndedDownloadTx(tx, id); err != nil {
				return err
			}
		}
		first, err = noteLimitWaitTx(ctx, tx, releaseID, string(reason))
		return err
	})
	return first, err
}

// holdFull holds a Release that could not be chosen because its Source filled up
// meanwhile, and says so. Any other error comes back unchanged, and a Slot taken
// meanwhile is left alone, and so is one that still has a Download of its own:
// the search then puts it back where it was.
func (s *Searcher) holdFull(ctx context.Context, err error, slotIDs []int64, releaseID int64, name string, by domain.Actor) error {
	full := sourceFull(err)
	if full == nil {
		return err
	}
	if s.followsDownload(ctx, slotIDs) {
		return nil
	}
	if err := s.settleHeldMany(ctx, slotIDs, releaseID, name, full.until, by); err != nil {
		if errors.Is(err, ErrBusy) {
			return nil
		}
		return err
	}
	first, err := s.sayLimit(ctx, slotIDs, releaseID, full.why, by)
	if err != nil {
		return err
	}
	for _, id := range slotIDs {
		s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotHeld, "reason": full.why})
	}
	// A Release that waits again, window after window, is said once.
	if first && len(slotIDs) > 0 {
		titleID, _ := mediafiles.SlotTitleID(ctx, s.Store.Read(), slotIDs[0])
		for _, id := range slotIDs {
			s.addEvent(ctx, by, nil, titleID, id, EventReleaseHeld, "Holding "+strings.TrimSpace(name), map[string]any{"release_id": releaseID, "reason": full.why})
		}
	}
	return nil
}

// handLimit is why a person's pick of rel goes over its Source's limit, or "".
// The pick needs force then, so the person sees the limit and decides.
func (s *Searcher) handLimit(ctx context.Context, rel domain.Release) string {
	var src domain.Source
	db, now := s.Store.Read(), time.Now().UTC()
	if database.Get(ctx, db, "sources", rel.SourceID, &src) != nil {
		return ""
	}
	if full := limitReached(ctx, db, src, now, 0); full != nil && !counted(ctx, db, src, rel.ID, now) {
		return full.why
	}
	return ""
}

// handRoomTx is handLimit read again inside the write of a pick not forced, for
// a Source that filled up since.
func handRoomTx(ctx context.Context, tx *sql.Tx, releaseID int64, force bool) error {
	if full := sourceFull(grabRoomTx(ctx, tx, releaseID)); full != nil && !force {
		return &NeedsForceError{Reasons: []string{full.why}}
	}
	return nil
}

// limitViews says on every listed Release whose Source has no pick left that
// choosing it goes over the limit. It does not set NeedsForce: the first click
// must still bring back all the other reasons to ask, such as a copy as good.
// The views come back changed; the given ones are not touched.
func limitViews(ctx context.Context, db *sql.DB, vs []ReleaseView, now time.Time) []ReleaseView {
	out := slices.Clone(vs)
	fulls := map[int64]*sourceFullError{}
	for i := range out {
		v := &out[i]
		full, read := fulls[v.SourceID]
		if !read {
			var src domain.Source
			if database.Get(ctx, db, "sources", v.SourceID, &src) == nil {
				full = limitReached(ctx, db, src, now, 0)
			}
			fulls[v.SourceID] = full
		}
		if full == nil || v.State == "chosen" {
			continue
		}
		// In place of what the search said about it then.
		v.Reasons = slices.DeleteFunc(slices.Clone(v.Reasons), func(r Reason) bool { return strings.HasSuffix(r.Code, "."+limitRule) })
		v.Reasons = append(v.Reasons, Reason{Code: "limit." + limitRule, Effect: "fail", Text: full.why})
	}
	return out
}

// limitHoldsWithRoom lists the Slots waiting only for a Source's limit that has
// room before the time worked out for it: the limit was raised or taken off, or
// a pick never left.
func (s *Searcher) limitHoldsWithRoom(ctx context.Context, now time.Time) ([]mediafiles.Slot, error) {
	db := s.Store.Read()
	slots, err := mediafiles.HeldSlotsWaiting(ctx, db, now)
	if err != nil {
		return nil, err
	}
	var ids []int64
	slots = slices.DeleteFunc(slots, func(sl mediafiles.Slot) bool { return !mediafiles.WaitsForLimit(sl) })
	for _, sl := range slots {
		ids = append(ids, *sl.HeldReleaseID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	of, err := sourcesOfReleases(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	room := map[int64]bool{}
	var out []mediafiles.Slot
	for _, sl := range slots {
		id, ok := of[*sl.HeldReleaseID]
		if !ok {
			continue
		}
		if _, read := room[id]; !read {
			var src domain.Source
			room[id] = database.Get(ctx, db, "sources", id, &src) == nil && limitReached(ctx, db, src, now, 0) == nil
		}
		if room[id] {
			out = append(out, sl)
		}
	}
	return out, nil
}

// endLimitWaits makes the Slots of limitHoldsWithRoom due now, so grabHeld takes
// them with all its checks.
func (s *Searcher) endLimitWaits(ctx context.Context, now time.Time) error {
	slots, err := s.limitHoldsWithRoom(ctx, now)
	if err != nil || len(slots) == 0 {
		return err
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, sl := range slots {
			if held, err := mediafiles.HeldReleaseOf(ctx, tx, sl.ID); err != nil {
				return err
			} else if held.Valid && held.Int64 == *sl.HeldReleaseID {
				if err := mediafiles.SetSlotHeldTx(tx, sl.ID, held.Int64, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// lookPastLimit puts Slots waiting only for a Source's limit back to looking, for
// the missing search that is about to ask every Source for them: another one may
// have a Release, and the one let go stays a candidate. A pack or album goes as
// a whole, so the Slots of one listed Slot's Release come back in the list too.
func (s *Searcher) lookPastLimit(ctx context.Context, list []missingSlot, by domain.Actor) ([]missingSlot, error) {
	if !slices.ContainsFunc(list, func(f missingSlot) bool { return f.held }) {
		return list, nil
	}
	in := map[int64]bool{}
	for _, f := range list {
		in[f.id] = true
	}
	out := slices.Clone(list)
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, f := range list {
			if !f.held {
				continue
			}
			held, err := mediafiles.HeldReleaseOf(ctx, tx, f.id)
			if err != nil {
				return err
			}
			if !held.Valid {
				continue // let go with another Slot of its Release, or chosen since it was listed
			}
			with, _, err := mediafiles.WaitersTx(tx, held.Int64, f.id)
			if err != nil {
				return err
			}
			for _, id := range with {
				if err := letGoTx(tx, id, held.Int64, by); err != nil {
					return err
				}
				if !in[id] {
					in[id] = true
					part, err := slotPartTx(tx, id)
					if err != nil {
						return err
					}
					out = append(out, missingSlot{id: id, part: part, ver: f.ver, kind: f.kind})
				}
			}
		}
		return nil
	})
	return out, err
}

// lookPastPart does the same for a season or album about to be searched: by a
// person, or by a queued search after the feed held its Slots again.
func (s *Searcher) lookPastPart(ctx context.Context, partID, versionID int64, by domain.Actor) error {
	list, err := limitWaitsOf(ctx, s.Store.Read(), partID, versionID)
	if err == nil && len(list) > 0 {
		_, err = s.lookPastLimit(ctx, list, by)
	}
	return err
}

// letGoTx ends one Slot's wait for a limit and puts it back to looking.
func letGoTx(tx *sql.Tx, slotID, releaseID int64, by domain.Actor) error {
	if err := passOverHeldTx(tx, slotID, 0, by); err != nil {
		return err
	}
	if err := loseForSlotTx(tx, releaseID, slotID); err != nil {
		return err
	}
	to := mediafiles.SlotWanted
	if has, err := mediafiles.SlotHasFileTx(tx, slotID); err != nil {
		return err
	} else if has {
		to = mediafiles.SlotBetterWanted
	}
	return mediafiles.MoveSlotTx(tx, slotID, to, lookPastWhy, by)
}

// lookPastWhy is the reason of a Slot lookPastLimit let go, until its search runs.
const lookPastWhy = "waiting for an indexer's pick limit; asking the other indexers too"
