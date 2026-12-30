package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// policyAsk is one candidate sent to a release-policy provider: its place in the
// judged list and the Slots it matches.
type policyAsk struct {
	idx   int
	slots []int64
}

// policyView is a provider's answer for one judging pass, keyed by the
// request-local IDs the pass sent (candidate: index+1, slot: order of first
// use).
type policyView struct {
	provider string
	advice   map[int]releasepolicy.Advice
	upgrades map[[2]int]string
	local    map[int64]int
	asked    map[int]bool
}

// A provider that cannot answer (down, slow, replaced) yields nil: the next evaluation of a policy-held release runs the stock picker, as the proposal says; cleanup alone keeps holds.
// policyEvaluate asks the profile's provider about the candidates. It returns
// nil when there is nothing to ask, no provider is wired, or the provider
// could not answer: no advice means the stock picker alone.
func (s *Searcher) policyEvaluate(ctx context.Context, provider string, all []found, asks []policyAsk, current map[int64]string) *policyView {
	if provider == "" || s.ReleasePolicy == nil || len(asks) == 0 {
		return nil
	}
	pv := &policyView{provider: provider, local: map[int64]int{}, asked: map[int]bool{}}
	var req releasepolicy.Request
	for _, a := range asks {
		c := releasepolicy.Candidate{ID: a.idx + 1, Name: all[a.idx].item.Title}
		for _, id := range a.slots {
			n, ok := pv.local[id]
			if !ok {
				n = len(pv.local) + 1
				pv.local[id] = n
				req.Slots = append(req.Slots, releasepolicy.Slot{ID: n, CurrentName: current[id]})
			}
			if !slices.Contains(c.Slots, n) {
				c.Slots = append(c.Slots, n)
			}
		}
		req.Candidates = append(req.Candidates, c)
		pv.asked[a.idx] = true
	}
	// Before asking and again before any advice is used: a provider that is gone or replaced has no effect, on any candidate.
	var all2 []int64
	for id := range pv.local {
		all2 = append(all2, id)
	}
	if !s.policySelected(ctx, provider, all2) {
		return nil
	}
	ans, err := s.ReleasePolicy(ctx, provider, req, func() bool { return s.policySelected(ctx, provider, all2) })
	if err != nil || !s.policySelected(ctx, provider, all2) {
		return nil
	}
	pv.advice = map[int]releasepolicy.Advice{}
	for _, a := range ans.Candidates {
		pv.advice[a.ID] = a
	}
	pv.upgrades = map[[2]int]string{}
	for _, u := range ans.Upgrades {
		pv.upgrades[[2]int{u.Candidate, u.Slot}] = attributed(provider, u.Reason, "counts as an upgrade")
	}
	return pv
}

// attributed names the provider in front of its reason, which stays plain text.
func attributed(provider, reason, fallback string) string {
	if strings.TrimSpace(reason) == "" {
		reason = fallback
	}
	return provider + ": " + reason
}

// prepare sets what advice does to the Release before it is judged.
func (pv *policyView) prepare(idx int, rel *mediafiles.ReleaseFacts) {
	if pv == nil {
		return
	}
	a, ok := pv.advice[idx+1]
	if !ok {
		return
	}
	rel.PolicyPrefer = a.Prefer
	if a.Gate == releasepolicy.GateReject {
		rel.PolicyReject = attributed(pv.provider, a.Reason, "refused by the release policy")
	}
}

// upgrades maps each Slot of the candidate to the advised-upgrade reason.
func (pv *policyView) upgradesOf(idx int) map[int64]string {
	if pv == nil {
		return nil
	}
	var out map[int64]string
	for id, n := range pv.local {
		if r, ok := pv.upgrades[[2]int{idx + 1, n}]; ok {
			if out == nil {
				out = map[int64]string{}
			}
			out[id] = r
		}
	}
	return out
}

// finish records the advice on a judged verdict and applies a hold_auto gate
// to a passing one. Called after every stock hold is known, before ranking.
func (pv *policyView) finish(idx int, v *mediafiles.Verdict) {
	if pv == nil {
		return
	}
	a, ok := pv.advice[idx+1]
	if pv.asked[idx] && (len(pv.advice) > 0 || len(pv.upgrades) > 0) {
		// Advice on any candidate shapes the rank of every other one asked in the batch.
		v.PolicyBatch = pv.provider
	}
	if ok && (a.Prefer || a.Gate != "" || a.Badge != "") || len(pv.upgradesOf(idx)) > 0 {
		v.PolicyProvider = pv.provider
		v.PolicyBadge = a.Badge
	}
	if ok && a.Gate == releasepolicy.GateHoldAuto && v.Passed {
		v.PolicyHold, v.Outcome, v.HoldUntil = true, "held", nil
		v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "wait", Rule: "policy_hold", Effect: "hold",
			Detail: attributed(pv.provider, a.Reason, "held until the release policy accepts it")})
	}
}

// currentReleaseName is the stored release name of the copy a Slot holds, or ""
// when it holds none or no name is stored. Paths are never used.
func (s *Searcher) currentReleaseName(ctx context.Context, sl mediafiles.Slot) string {
	if sl.FileID == nil {
		return ""
	}
	var f mediafiles.File
	if err := mediafiles.LoadFile(ctx, s.Store.Read(), *sl.FileID, &f); err != nil || f.State != "present" || f.ReleaseName == nil {
		return ""
	}
	return *f.ReleaseName
}

type policyGuardKey struct{}

// guarded marks a settlement as shaped by the verdict's provider, so the write
// that settles it checks the provider is live and its profile still selects it.
// A verdict no provider shaped, and a person's pick, settle unguarded.
func guarded(ctx context.Context, v mediafiles.Verdict) context.Context {
	provider := v.PolicyProvider
	if provider == "" {
		provider = v.PolicyBatch
	}
	if provider == "" {
		return ctx
	}
	return context.WithValue(ctx, policyGuardKey{}, provider)
}

// policyTx runs inside a settling write. It refuses (ErrBusy) when a guarded
// settlement's provider is gone or any of the Slots' profiles no longer selects it.
func (s *Searcher) policyTx(ctx context.Context, tx *sql.Tx, slotIDs []int64) error {
	if err := dueTx(ctx, tx, slotIDs); err != nil {
		return err
	}
	provider, _ := ctx.Value(policyGuardKey{}).(string)
	if provider == "" {
		return nil
	}
	if s.ReleasePolicyLive != nil && !s.ReleasePolicyLive(provider) {
		return stale(provider)
	}
	for _, id := range slotIDs {
		selected, err := mediafiles.SlotReleasePolicyTx(tx, id)
		if err != nil {
			return err
		}
		if selected != provider {
			return stale(provider)
		}
	}
	return nil
}

type dueKey struct{}

type dueExpect struct {
	releaseID int64
	now       time.Time
}

// withDue marks a settlement as the grab of a timed hold that came due: every Slot must still hold this Release with its wait over when the write runs.
func withDue(ctx context.Context, releaseID int64, now time.Time) context.Context {
	return context.WithValue(ctx, dueKey{}, dueExpect{releaseID, now})
}

// dueTx runs inside a settling write; it refuses when a due grab's Slot no longer holds the expected Release with an ended timed wait.
func dueTx(ctx context.Context, tx *sql.Tx, slotIDs []int64) error {
	d, ok := ctx.Value(dueKey{}).(dueExpect)
	if !ok {
		return nil
	}
	for _, id := range slotIDs {
		due, err := mediafiles.SlotStillDueTx(tx, id, d.releaseID, d.now)
		if err != nil {
			return err
		}
		if !due {
			return fmt.Errorf("%w: the hold changed: %w", ErrBusy, errHoldChanged)
		}
	}
	return nil
}

var errHoldChanged = errors.New("hold changed")

// errPolicyStale marks a settlement refused because its provider is gone or no longer selected. It wraps ErrBusy.
var errPolicyStale = errors.New("stale release policy")

func stale(provider string) error {
	return fmt.Errorf("%w: the release policy %s is no longer in use: %w", ErrBusy, provider, errPolicyStale)
}

// settleLost handles a settlement for slotIDs that failed. The Release is passed over unless other Slots hold it for their own reasons. After a stale provider the Slots it was for may keep holding it too; after a lost race they may not, or they would wait for good.
func (s *Searcher) settleLost(ctx context.Context, err error, releaseID int64, slotIDs []int64, by domain.Actor) {
	if !errors.Is(err, ErrBusy) && !errors.Is(err, errHoldChanged) {
		return
	}
	stale := errors.Is(err, errPolicyStale) || errors.Is(err, errHoldChanged)
	_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
		held, err := mediafiles.SlotsHeldBy(tx, releaseID)
		if err != nil || slices.ContainsFunc(held, func(h mediafiles.HeldSlot) bool { return stale || !slices.Contains(slotIDs, h.ID) }) {
			return err
		}
		return passOverOpenTx(tx, releaseID, by)
	})
}

// policySelected says the provider is live and every Slot's profile still selects it.
func (s *Searcher) policySelected(ctx context.Context, provider string, slotIDs []int64) bool {
	if s.ReleasePolicyLive != nil && !s.ReleasePolicyLive(provider) {
		return false
	}
	for _, id := range slotIDs {
		if sel, err := mediafiles.SlotReleasePolicy(ctx, s.Store.Read(), id); err != nil || sel != provider {
			return false
		}
	}
	return true
}

// settleHeldFor holds the Release for the Slots: until its wait is over, or with
// no end when a release policy holds it. A Release held only for stalling
// leaves the Slots looking instead (errKeptLooking).
func (s *Searcher) settleHeldFor(ctx context.Context, slotIDs []int64, releaseID int64, name string, v mediafiles.Verdict, by domain.Actor) error {
	ctx = guarded(ctx, v)
	if v.PolicyHold || v.HoldUntil == nil {
		return s.settlePolicyHeld(ctx, slotIDs, releaseID, name, v.PolicyProvider, by)
	}
	if stallHeld(v, time.Now()) {
		return s.keepLooking(ctx, slotIDs, releaseID, name, *v.HoldUntil, by)
	}
	if err := s.settleHeldMany(ctx, slotIDs, releaseID, name, *v.HoldUntil, by); err != nil {
		return err
	}
	if why := limitWhy(v); why != "" {
		_, err := s.sayLimit(ctx, slotIDs, releaseID, why, by)
		return err
	}
	return nil
}

// settlePolicyHeld holds a Release for the Slots with no end time and records
// the provider as each Slot's owner in the Release's verdict (policy_holds, Slot id
// to provider id). Everything happens in one write, after the Slots are read again.
func (s *Searcher) settlePolicyHeld(ctx context.Context, slotIDs []int64, releaseID int64, name, provider string, by domain.Actor) error {
	if len(slotIDs) == 0 {
		return errors.New("no Slot to hold the Release for")
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := s.policyTx(ctx, tx, slotIDs); err != nil {
			return err
		}
		for _, id := range slotIDs {
			from, err := choiceStateTx(tx, id)
			if err != nil {
				return err
			}
			if !slices.Contains(pickStates, from) {
				return busyErr(from)
			}
		}
		for _, id := range slotIDs {
			if err := passOverHeldTx(tx, id, releaseID, by); err != nil {
				return err
			}
			if err := moveSlotTx(tx, id, mediafiles.SlotHeld, "holding "+name, by, releaseID); err != nil {
				return err
			}
		}
		if err := pickReleaseTx(tx, releaseID, "held", nil, slotIDs, by); err != nil {
			return err
		}
		return setPolicyHoldTx(tx, releaseID, slotIDs, provider)
	})
	s.settleLost(ctx, err, releaseID, slotIDs, by)
	return err
}

// dueHeldBlocked asks the Slot's provider about a Release whose timed wait is over,
// so a candidate the policy now holds or refuses is not grabbed merely because
// an older wait came due. A hold becomes a policy hold; a refusal sends the
// Slot back to looking. With no provider, no answer or no advice the Release goes
// on as in the stock picker.
func (s *Searcher) dueHeldBlocked(ctx context.Context, sl mediafiles.Slot, rel domain.Release, by domain.Actor, now time.Time) bool {
	if s.ReleasePolicy == nil {
		return false
	}
	c, err := s.loadSlot(ctx, sl.ID)
	if err != nil {
		return false
	}
	provider := c.pr.Body.ReleasePolicy
	if provider == "" || c.sl.State != mediafiles.SlotHeld {
		return false
	}
	var cur string
	if c.cur != nil {
		cur = s.currentReleaseName(ctx, c.sl)
	}
	pv := s.policyEvaluate(ctx, provider, []found{{item: Item{Title: rel.Name}}}, []policyAsk{{idx: 0, slots: []int64{sl.ID}}}, map[int64]string{sl.ID: cur})
	if pv == nil {
		return false
	}
	a := pv.advice[1]
	switch a.Gate {
	case releasepolicy.GateHoldAuto:
		why := attributed(provider, a.Reason, "held until the release policy accepts it")
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			if !s.stillDueHeld(ctx, tx, sl.ID, rel.ID, provider, now) {
				return nil
			}
			if err := setPolicyHoldTx(tx, rel.ID, []int64{sl.ID}, provider); err != nil {
				return err
			}
			return mediafiles.SetSlotReasonTx(tx, sl.ID, "holding "+rel.Name+": "+why, by)
		})
		return true
	case releasepolicy.GateReject:
		why := attributed(provider, a.Reason, "refused by the release policy")
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			if !s.stillDueHeld(ctx, tx, sl.ID, rel.ID, provider, now) {
				return nil
			}
			if err := refusePolicySlotTx(tx, rel.ID, sl.ID, why); err != nil {
				return err
			}
			return unholdTx(tx, rel.ID, "Held Release refused: "+why, by, sl.ID)
		})
		return true
	}
	return false
}

// stillDueHeld says, inside the write, that the Slot still waits on the Release and the same provider is live and selected by its profile, so a delayed answer applies only to what it was asked about.
func (s *Searcher) stillDueHeld(ctx context.Context, tx *sql.Tx, slotID, releaseID int64, provider string, now time.Time) bool {
	if due, err := mediafiles.SlotStillDueTx(tx, slotID, releaseID, now); err != nil || !due {
		return false
	}
	if s.ReleasePolicyLive != nil && !s.ReleasePolicyLive(provider) {
		return false
	}
	selected, err := mediafiles.SlotReleasePolicyTx(tx, slotID)
	return err == nil && selected == provider
}

// policyUpgrades asks each provider the Slots' profiles select, once for the
// release name, which of the Slots it improves, for a person's pick of a pack. It
// reads advice fresh; with no provider, none wired or no answer it is empty and
// the stock comparison stands. Hard and protected checks stay the caller's.
func (s *Searcher) policyUpgrades(ctx context.Context, name string, slotIDs []int64) map[int64]string {
	if s.ReleasePolicy == nil {
		return nil
	}
	byProvider := map[string][]int64{}
	current := map[int64]string{}
	for _, id := range slotIDs {
		c, err := s.loadSlot(ctx, id)
		if err != nil || c.cur == nil || c.pr.Body.ReleasePolicy == "" || slotHasProtectedCopy(ctx, s.Store.Read(), id) {
			continue
		}
		byProvider[c.pr.Body.ReleasePolicy] = append(byProvider[c.pr.Body.ReleasePolicy], id)
		current[id] = s.currentName(ctx, c)
	}
	var out map[int64]string
	for provider, ids := range byProvider {
		pv := s.policyEvaluate(ctx, provider, []found{{item: Item{Title: name}}}, []policyAsk{{idx: 0, slots: ids}}, current)
		for id, r := range pv.upgradesOf(0) {
			if out == nil {
				out = map[int64]string{}
			}
			out[id] = r
		}
	}
	return out
}

// gainsAdvised is mediafiles.Gains for a Slot with a release policy's advised upgrade, compared under the Version's effective rules as Judge reads them.
func gainsAdvised(rel mediafiles.ReleaseFacts, c slotCtx, upgrade string) bool {
	if upgrade == "" {
		return mediafiles.Gains(rel, c.pr.Body, c.cur)
	}
	rel.PolicyUpgrade = upgrade
	ok, _ := mediafiles.GainsWithPolicy(rel, withVersionAudio(c.pr.Body, c.ver.AudioLanguages), c.cur)
	return ok
}
