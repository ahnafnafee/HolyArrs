package sources

import (
	"context"
	"fmt"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const earlyEpisodeRetry = time.Hour
const earlyEpisodeBatch = 10

// earlyEpisodeSlots looks ahead only by the configured early-release grace.
// Look for one episode at a time without opening the gate for a whole season.
func (s *Searcher) earlyEpisodeSlots(ctx context.Context, now time.Time, srcs []domain.Source) ([]int64, error) {
	if s.Queue == nil || Setting(ctx, s.Store.Read(), SettingMissingShows) == "false" {
		return nil, nil
	}
	hasTV := false
	for _, src := range srcs {
		if src.UseFor.AutoSearch && src.Format != "rss" && handlesTV(src) {
			hasTV = true
			break
		}
	}
	grace := Checks(ctx, s.Store.Read()).Grace
	if !hasTV || grace <= 0 {
		return nil, nil
	}
	f := missingFilter{States: []string{string(mediafiles.SlotNotOutYet)}, Only: "show", EarlyShow: true}
	query := "SELECT s.id" + f.from() + `
		AND i.air_date > ? AND i.air_date <= ?
		AND (i.last_searched_at IS NULL OR i.last_searched_at <= ?)
		AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.dedupe_key = 'search_slot:' || s.id
			AND j.state IN ('queued', 'running'))
		ORDER BY i.air_date, s.id LIMIT ?`
	args := append(f.args(true, false), database.FormatTime(now), database.FormatTime(now.Add(grace)),
		database.FormatTime(now.Add(-earlyEpisodeRetry)), earlyEpisodeBatch)
	rows, err := s.Store.Read().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Searcher) queueEarlyEpisodes(ctx context.Context, now time.Time, srcs []domain.Source) error {
	ids, err := s.earlyEpisodeSlots(ctx, now, srcs)
	if err != nil {
		return err
	}
	for i, id := range ids {
		_, _, err := s.Queue.EnqueueAt(ctx, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: id},
			map[string]any{"early_episode": true}, fmt.Sprintf("search_slot:%d", id), domain.System, now.Add(time.Duration(i)*bulkStagger))
		if err != nil {
			return err
		}
	}
	return nil
}
