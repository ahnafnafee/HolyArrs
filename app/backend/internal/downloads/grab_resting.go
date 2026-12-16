package downloads

import (
	"context"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// firstBack is when the first resting Downloader of list takes sends again;
// zero when none of them is resting. A paused one waits on a person, not a time.
func firstBack(list []domain.Downloader, now time.Time) time.Time {
	var first time.Time
	for _, d := range list {
		if d.State != "disabled" && d.BackoffUntil != nil && d.BackoffUntil.After(now) && (first.IsZero() || d.BackoffUntil.Before(first)) {
			first = *d.BackoffUntil
		}
	}
	return first
}

// firstBackNow is firstBack for the stored state of these Downloaders.
func (m *Manager) firstBackNow(ctx context.Context, ids []int64, now time.Time) time.Time {
	var list []domain.Downloader
	for _, id := range ids {
		var d domain.Downloader
		if database.Get(ctx, m.Store.Read(), "downloaders", id, &d) == nil {
			list = append(list, d)
		}
	}
	return firstBack(list, now)
}
