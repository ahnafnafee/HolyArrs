package main

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

// registerWetrakr registers the WeTrakr watchlist job with the other kinds;
// a pass before startWetrakr finds nothing to do.
func registerWetrakr(q *jobs.Queue) *atomic.Pointer[requests.Wetrakr] {
	var at atomic.Pointer[requests.Wetrakr]
	q.Handle(requests.KindWetrakr, func(ctx context.Context, r *jobs.Run) error {
		if w := at.Load(); w != nil {
			return w.Run(ctx, r)
		}
		r.SetResult(map[string]any{"skipped": "starting"})
		return nil
	})
	q.ProbeSchedule(requests.KindWetrakr, func(ctx context.Context, now time.Time) (bool, any, error) {
		if w := at.Load(); w != nil {
			return w.Probe(ctx, now)
		}
		return false, nil, nil
	})
	return &at
}

// startWetrakr builds the WeTrakr sync and has asks go to it after Plex.
func startWetrakr(asks *requests.Service, vault *secrets.Vault, version string,
	plex func(context.Context, bool, int64, []int64), at *atomic.Pointer[requests.Wetrakr]) *requests.Wetrakr {
	w := &requests.Wetrakr{Asks: asks, Vault: vault, Base: env("HOLYARRS_WETRAKR_URL", requests.DefaultWetrakrAPI),
		Agent: "HolyArrs/" + version + " (+https://holyarrs.com)"}
	at.Store(w)
	asks.WatchAdd = func(ctx context.Context, add bool, askID int64, users []int64) {
		plex(ctx, add, askID, users)
		w.Push(ctx, add, askID, users)
	}
	return w
}
