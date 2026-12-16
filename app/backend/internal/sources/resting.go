package sources

import (
	"context"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// retryResting tries each paused Source the feed does not read once its
// wait is over, so one that failed while the network was still starting
// goes back to working on its own instead of waiting for a search.
func (s *Searcher) retryResting(ctx context.Context, srcs []domain.Source) {
	for _, src := range srcs {
		if !restingOffFeed(src) {
			continue
		}
		err := s.tryAgain(ctx, src)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.pause(ctx, src, err)
			continue
		}
		s.recovered(ctx, src)
	}
}

// RetryStartup tries every failing Source, feed or not, whose wait is over,
// while HolyArrs has only just started: the next feed check is too far off
// for a VPN that came up a few minutes late. A Source still down waits again
// without another line in History. It runs a little past startupGrace, so a
// last failure inside it gets its one retry.
func (s *Searcher) RetryStartup(ctx context.Context) error {
	if !s.on() || time.Since(startedAt) > startupGrace+2*time.Minute {
		return nil
	}
	srcs, err := database.Select[domain.Source](ctx, s.Store.Read(), "sources",
		"(state = 'enabled' OR (state = 'paused' AND paused_until <= ?)) ORDER BY priority, id", database.FormatTime(time.Now().UTC()))
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, src := range srcs {
		// Only one that could not be reached: asking again each minute after a
		// refused sign-in or a block could get the account locked.
		if !resting(src) || src.State == "paused" && (src.PauseReason == nil || *src.PauseReason != KindDown) {
			continue
		}
		wg.Add(1)
		// Side by side, so one that times out does not hold up the rest.
		go func() {
			defer wg.Done()
			jobs.Guard("startup retry", func() {
				err := s.tryAgain(ctx, src)
				switch {
				case ctx.Err() != nil:
				case err != nil:
					s.pauseQuietly(ctx, src, err)
				default:
					s.recovered(ctx, src)
				}
			})
		}()
	}
	wg.Wait()
	return nil
}

// tryAgain asks a Source whether it answers.
func (s *Searcher) tryAgain(ctx context.Context, src domain.Source) error {
	cl, err := s.client(ctx, src)
	if err == nil {
		_, err = cl.Test(ctx) // the client records the call for the Source's stats
	}
	return err
}

// resting is a Source that shows a failure: a paused one (callers only load
// those whose wait is over) or an enabled one whose last test failed, as when
// the network was still starting.
func resting(src domain.Source) bool {
	return src.State == "paused" || src.State == "enabled" && src.Extra[extraTestFailed] != ""
}

// restingOffFeed is a resting Source the feed check does not read.
func restingOffFeed(src domain.Source) bool {
	return !src.UseFor.Feed && resting(src)
}

// carriesFailure says a Source still shows an old failure that one good call
// clears: a failure count, a block note or a failed test.
func carriesFailure(src domain.Source) bool {
	for _, k := range []string{"failures", "block", extraTestFailed} {
		if _, ok := src.Extra[k]; ok {
			return true
		}
	}
	return false
}
