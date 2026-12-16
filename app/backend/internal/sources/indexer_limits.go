package sources

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The indexer limits on Settings > Indexers; 0 is no limit.
const (
	SettingMinimumAge  = "minimum_age_minutes"
	SettingRetention   = "retention_days"
	SettingMaximumSize = "maximum_size_mb"
)

type indexerLimits struct{ minAge, retention, maxSize int }

func readIndexerLimits(ctx context.Context, db *sql.DB) indexerLimits {
	n := func(k string) int {
		v, err := strconv.Atoi(Setting(ctx, db, k))
		if err != nil || v < 0 {
			return 0
		}
		return v
	}
	return indexerLimits{n(SettingMinimumAge), n(SettingRetention), n(SettingMaximumSize)}
}

// refuseOverLimits refuses a passing Release outside the indexer limits:
// a Usenet post too new or past retention, or any Release too big. A post
// with no date is never refused for its age.
func (s *Searcher) refuseOverLimits(ctx context.Context, rels []mediafiles.ReleaseFacts, vs []mediafiles.Verdict, now time.Time) {
	l := readIndexerLimits(ctx, s.Store.Read())
	if l == (indexerLimits{}) {
		return
	}
	for i := range vs {
		if !vs[i].Passed {
			continue
		}
		if why := l.over(rels[i], now); why != "" {
			vs[i].Passed, vs[i].Outcome, vs[i].HoldUntil = false, "refused", nil
			vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "hard", Rule: "indexer_limits", Effect: "fail", Detail: why})
		}
	}
}

func (l indexerLimits) over(r mediafiles.ReleaseFacts, now time.Time) string {
	if l.maxSize > 0 && r.Size > int64(l.maxSize)<<20 {
		return fmt.Sprintf("larger than the %d MB most", l.maxSize)
	}
	if r.Protocol == "torrent" || r.PublishedAt.IsZero() {
		return ""
	}
	age := now.Sub(r.PublishedAt)
	if l.minAge > 0 && age < time.Duration(l.minAge)*time.Minute {
		return fmt.Sprintf("posted less than %d minutes ago", l.minAge)
	}
	if l.retention > 0 && age > time.Duration(l.retention)*24*time.Hour {
		return fmt.Sprintf("older than the %d days retention", l.retention)
	}
	return ""
}
