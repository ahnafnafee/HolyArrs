package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// KindRefreshTitles is the 24 h details refresh, or every movie by hand.
const KindRefreshTitles = "refresh_titles"

// Refresh rule numbers (Radarr's movie refresh, backend/jobs.md task 7).
const (
	refreshStale   = 180 * 24 * time.Hour // always refresh after this
	refreshFresh   = 12 * time.Hour       // never refresh before this
	physicalWindow = 30 * 24 * time.Hour  // refresh while the physical release is this recent
	changedListAge = 14 * 24 * time.Hour  // the changed list is used when the last run is newer
)

// ScoreFillPerRun is how many movies, and how many shows, with no score yet
// a scheduled refresh adds, so a large Library fills over a few runs.
const ScoreFillPerRun = 300

// PosterRetryPerRun is how many movies still without a poster a scheduled
// refresh tries again, so a large Library is not looked up whole.
const PosterRetryPerRun = 300

// NeedsScore is true for a title not looked up since scores were kept,
// not dropped by the source and not fetched within fresh.
func NeedsScore(t mediafiles.Title, now time.Time, fresh time.Duration) bool {
	return t.Score == nil && t.DroppedAt == nil && (t.RefreshedAt == nil || now.Sub(*t.RefreshedAt) >= fresh)
}

// ShouldRefresh applies the refresh rules, in order, to a Title that is not
// on the changed list: over 180 days since the last fetch, yes; under 12
// hours, no; announced or in cinemas, yes; released with the physical date
// in the last 30 days, yes; otherwise no. why says which rule decided.
func ShouldRefresh(t mediafiles.Title, now time.Time) (yes bool, why string) {
	if t.RefreshedAt == nil {
		return true, "never fetched"
	}
	age := now.Sub(*t.RefreshedAt)
	switch {
	case age > refreshStale:
		return true, "last fetch over 180 days ago"
	case age < refreshFresh:
		return false, "last fetch under 12 hours ago"
	}
	switch Stage(DatesOf(t), now) {
	case StageAnnounced:
		return true, "announced"
	case StageInCinemas:
		return true, "in cinemas"
	}
	if p := t.PhysicalDate; p != nil && !now.Before(*p) && now.Sub(*p) <= physicalWindow {
		return true, "physical release in the last 30 days"
	}
	return false, "released"
}

// noPosterYet is true for a movie fetched at least 12 hours ago that still
// has no poster: a lookup that failed under load left it marked
// fetched, or flagged as dropped, without artwork. It is tried again.
func noPosterYet(t mediafiles.Title, now time.Time) bool {
	return len(t.Artwork) == 0 && t.RefreshedAt != nil && now.Sub(*t.RefreshedAt) >= refreshFresh
}

// changedSince is the time the changed list is asked from: the last start
// rounded down to the hour, minus 15 minutes.
func changedSince(lastStart time.Time) time.Time {
	return lastStart.UTC().Truncate(time.Hour).Add(-15 * time.Minute)
}

// RefreshPlan picks the Titles a refresh-all run covers. byHand covers every
// movie. Otherwise, when the last start is under 14 days ago and the
// provider has a changed list, the movies on it are refreshed; when that
// list is empty or unavailable the rules decide (ShouldRefresh); movies
// never fetched, or fetched without a poster (noPosterYet), are always included. Either
// way, up to ScoreFillPerRun movies with no score yet are added.
func (s *Service) RefreshPlan(ctx context.Context, byHand bool, lastStart *time.Time) (ids []int64, why map[int64]string, err error) {
	ts, err := database.Select[mediafiles.Title](ctx, s.Store.Read(), "titles", "kind = 'movie' AND state != 'removed' ORDER BY id")
	if err != nil {
		return nil, nil, err
	}
	why = map[int64]string{}
	now := s.now()
	if byHand {
		for _, t := range ts {
			ids, why[t.ID] = append(ids, t.ID), "by hand"
		}
		return ids, why, nil
	}
	var changed map[string]bool
	if cl, ok := s.Metadata.(metadata.ChangeLister); ok && lastStart != nil && now.Sub(*lastStart) < changedListAge {
		list, err := cl.Changed(ctx, changedSince(*lastStart))
		switch {
		case err == nil:
			changed = map[string]bool{}
			for _, id := range list {
				changed[id] = true
			}
		case errors.Is(err, metadata.ErrNoChangeList):
		default:
			log.Printf("library: changed list: %v; using the refresh rules", err)
		}
	}
	filled, retried := 0, 0
	for _, t := range ts {
		if filled < ScoreFillPerRun && NeedsScore(t, now, refreshFresh) {
			ids, why[t.ID], filled = append(ids, t.ID), "no score yet", filled+1
			continue
		}
		w := ""
		if len(changed) > 0 {
			if changed[lookupID(t)] {
				w = "on the changed list"
			} else if t.RefreshedAt == nil { // never fetched, e.g. an unkept import
				w = "never fetched"
			}
		} else if yes, r := ShouldRefresh(t, now); yes {
			w = r
		}
		if w == "" && retried < PosterRetryPerRun && noPosterYet(t, now) {
			w, retried = "no poster yet", retried+1
		}
		if w != "" {
			ids, why[t.ID] = append(ids, t.ID), w
		}
	}
	return ids, why, nil
}

// AgainIfDown says whether a scheduled refresh stops here and runs again in a
// few minutes: every lookup so far failed and the metadata source is out of
// reach, as right after the computer starts. It stops after noAccessInARow
// lookups, so a network that swallows them is not waited on for the whole
// Library; the last try goes through them all, since another source may answer.
func AgainIfDown(r *jobs.Run, err error, tried, all, failed int) (stop bool, again error) {
	scheduled, _ := r.Job.Params["scheduled"].(bool)
	byHand, _ := r.Job.Params["by_hand"].(bool)
	early := tried >= noAccessInARow && r.Job.Attempt < r.Job.MaxAttempts
	if scheduled && !byHand && failed == tried && (tried == all || early) &&
		(errors.Is(err, metadata.ErrServiceUnavailable) || errors.Is(err, metadata.ErrMusicUnavailable)) {
		return true, r.Later(err)
	}
	return false, err
}

// noAccessInARow is how many lookups in a row the metadata server may
// refuse (a dropped install sign-in, which the install makes again by
// itself) before a run pauses. One refusal is the sign-in, not the
// movie: the next lookup asks with the new one.
const noAccessInARow = 3

// handleRefreshTitles refreshes the planned Titles one by one. A failure
// on one movie is recorded and the run goes on. A server that keeps
// refusing every lookup pauses the run instead of failing it: the Titles
// it never came to keep qualifying (they were never recorded as fetched),
// so the next run takes them.
func (s *Service) handleRefreshTitles(ctx context.Context, r *jobs.Run) error {
	byHand, _ := r.Job.Params["by_hand"].(bool)
	scheduled, _ := r.Job.Params["scheduled"].(bool)
	if scheduled && !byHand {
		on, err := s.movieRefreshScheduleOn(ctx)
		if err != nil {
			return err
		}
		if !on {
			r.SetResult(map[string]any{"refreshed": 0, "failed": []string{}, "dropped": 0, "stopped": "schedule_off"})
			return nil
		}
	}
	var last *time.Time
	if v, _ := r.Job.Params["last_start"].(string); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			last = &t
		}
	}
	ids, why, err := s.RefreshPlan(ctx, byHand, last)
	if err != nil {
		return err
	}
	var failed []string
	dropped, refused := 0, 0
	var paused []int64 // Titles the run never came to: the next run takes them
	for i, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if scheduled && !byHand {
			on, err := s.movieRefreshScheduleOn(ctx)
			if err != nil {
				return err
			}
			if !on {
				r.SetResult(map[string]any{"refreshed": i - len(failed), "failed": failed, "dropped": dropped, "stopped": "schedule_off"})
				return nil
			}
		}
		_ = r.Progress(ctx, float64(i)/float64(len(ids)), fmt.Sprintf("refreshing %d of %d", i+1, len(ids)))
		out, err := s.RefreshTitle(ctx, id, JobActor(r), &r.Job.ID)
		if err != nil {
			failed = append(failed, fmt.Sprintf("title %d: %v", id, err))
			if stop, again := AgainIfDown(r, err, i+1, len(ids), len(failed)); stop {
				return again
			}
			if !errors.Is(err, metadata.ErrNoAccess) {
				refused = 0
				continue
			}
			// A refused lookup (a 401 from the metadata server, or a
			// sign-in dropped and being made again) is the install's, not
			// this movie's: the run goes on so the rest are not abandoned
			// on the first answer. A server that keeps refusing pauses
			// the run here; nothing is recorded as fetched, so the Titles
			// left are still in the next plan.
			if refused++; refused >= noAccessInARow {
				paused = ids[i+1:]
				break
			}
			continue
		}
		refused = 0
		if out.Dropped {
			dropped++
		}
	}
	reasons := map[string]int{}
	for _, w := range why {
		reasons[w]++
	}
	result := map[string]any{"refreshed": len(ids) - len(failed) - len(paused), "failed": failed, "dropped": dropped, "why": reasons}
	if len(paused) == 0 {
		// Keep this series complete (#1203): the series' new movies, once a day.
		result["series_added"] = s.completeSeriesAfterRefresh(ctx, JobActor(r), 10*time.Minute)
	}
	if len(paused) > 0 {
		result["paused"], result["stopped"] = len(paused), "metadata_no_access"
		log.Printf("library: refresh paused: the metadata server refused %d lookups in a row; %d titles wait for the next run", noAccessInARow, len(paused))
	}
	r.SetResult(result)
	return nil
}

func (s *Service) movieRefreshScheduleOn(ctx context.Context) (bool, error) {
	var enabled bool
	err := s.Store.Read().QueryRowContext(ctx, "SELECT enabled FROM schedules WHERE kind = ?", KindRefreshTitles).Scan(&enabled)
	return enabled, err
}

// OpenGates moves Slots whose gate has opened from not_out_yet to wanted.
// It reads first and writes only when a Slot crosses, so an idle Library
// causes no disk writes.
func (s *Service) OpenGates(ctx context.Context) (int, error) {
	now := s.now()
	ids, err := database.Select[mediafiles.Title](ctx, s.Store.Read(), "titles", `state != 'removed' AND (gate_driver = 'announced' OR (gate_opens_at IS NOT NULL AND gate_opens_at <= ?))
		AND id IN (SELECT i.title_id FROM items i JOIN slots sl ON sl.item_id = i.id WHERE sl.state = 'not_out_yet')`, database.FormatTime(now))
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	n := 0
	for _, t := range ids {
		var opened []int64
		err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			var err error
			opened, _, err = applyGateTx(ctx, tx, t, now, domain.System)
			return err
		})
		if err != nil {
			return n, err
		}
		n += len(opened)
		s.gateEvents(ctx, t, opened, nil, domain.System, nil)
	}
	return n, nil
}

// GatesPass opens the movie, episode and album gates once (the supervisor
// runs it every minute). Each kind runs even when another failed; the
// first error is returned.
func (s *Service) GatesPass(ctx context.Context) error {
	var first error
	for _, g := range []struct {
		what string
		open func(context.Context) (int, error)
	}{{"gates", s.OpenGates}, {"episode gates", s.openEpisodeGates}, {"album gates", s.OpenTrackGates}} {
		if _, err := g.open(ctx); err != nil && ctx.Err() == nil {
			log.Printf("library: %s: %v", g.what, err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}
