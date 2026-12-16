package shows

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The ticks on a show's own page are what is kept (#1431). The server's rule
// is unchanged: an episode is looked for only when the show, its season and
// the episode are all on. These two calls keep the three in line in one
// step, so a tick never wakes up old ticks. The old-app API keeps Sonarr's
// meaning and does not use them.

// wakeShowTx runs before a tick goes on. A show that is off keeps nothing,
// so ticks left from before are cleared first and only the new tick is
// kept; the show goes on without new seasons.
func wakeShowTx(tx *sql.Tx, t *mediafiles.Title, ts, who string) error {
	if t.KeepUpToDate {
		return nil
	}
	if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'episode' AND keep_up_to_date = 1", ts, who, t.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'season' AND keep_up_to_date = 1", ts, who, t.ID); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE titles SET keep_up_to_date = 1, new_parts_policy = 'none', updated_at = ?, updated_by = ? WHERE id = ?", ts, who, t.ID)
	return err
}

// sleepShowTx runs after a tick goes off: a season with no episode kept goes
// off, and a show with nothing kept and no new seasons wanted goes off too.
func sleepShowTx(tx *sql.Tx, titleID, partID int64, ts, who string) error {
	if partID != 0 {
		if _, err := tx.Exec(`UPDATE parts SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE id = ? AND keep_up_to_date = 1
			AND NOT EXISTS (SELECT 1 FROM items WHERE part_id = parts.id AND kind = 'episode' AND keep_up_to_date = 1)`, ts, who, partID); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`UPDATE titles SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE id = ? AND keep_up_to_date = 1 AND new_parts_policy != 'all'
		AND NOT EXISTS (SELECT 1 FROM items WHERE title_id = titles.id AND kind = 'episode' AND keep_up_to_date = 1)`, ts, who, titleID)
	return err
}

// recheckAfter runs fn, then re-checks the title's files against Good
// enough, so a switched season or episode asks for a better copy, or stops
// asking, straight away rather than at the next save of the show.
func recheckAfter(ctx context.Context, titleID *int64, by domain.Actor, fn func(*sql.Tx) error) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return library.RecheckGoodEnoughTx(ctx, tx, *titleID, by)
	}
}

// TickEpisode switches one episode on a show's page. On: the show wakes
// (wakeShowTx) and a season that was off goes on with only this episode.
// Off: the season and show follow (sleepShowTx).
func (s *Service) TickEpisode(ctx context.Context, itemID int64, keep bool, by domain.Actor) (mediafiles.Item, error) {
	var it mediafiles.Item
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &it.TitleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "items", itemID, &it); err != nil {
			return err
		}
		if it.Kind != "episode" || it.PartID == nil {
			return database.ErrNotFound
		}
		if err := database.Get(ctx, tx, "titles", it.TitleID, &t); err != nil {
			return err
		}
		ts, who := database.FormatTime(s.Clock()), library.ActorText(by)
		if keep {
			if err := wakeShowTx(tx, &t, ts, who); err != nil {
				return err
			}
			var on bool
			if err := tx.QueryRow("SELECT keep_up_to_date FROM parts WHERE id = ?", *it.PartID).Scan(&on); err != nil {
				return err
			}
			if !on {
				if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE id = ?", ts, who, *it.PartID); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE part_id = ? AND kind = 'episode' AND keep_up_to_date = 1", ts, who, *it.PartID); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec("UPDATE items SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE id = ?", keep, ts, who, itemID); err != nil {
			return err
		}
		if !keep {
			if err := sleepShowTx(tx, t.ID, *it.PartID, ts, who); err != nil {
				return err
			}
		}
		return database.Get(ctx, tx, "items", itemID, &it)
	}))
	if err != nil {
		return it, err
	}
	label := fmt.Sprintf("S%02dE%02d", library.Deref(it.Numbers.Season), library.Deref(it.Numbers.Episode))
	word := map[bool]string{true: "on", false: "off"}[keep]
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &it.TitleID,
		Summary: fmt.Sprintf("%s %s: Keep up to date %s", t.Name, label, word), Data: map[string]any{"item_id": it.ID, "keep_up_to_date": keep},
		GroupKey: library.GroupKey(it.TitleID)})
	return it, nil
}

// TickSeason switches one season and all its episodes on a show's page,
// with the show following as in TickEpisode.
func (s *Service) TickSeason(ctx context.Context, titleID int64, number int, keep bool, by domain.Actor) error {
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &titleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		var partID int64
		if err := tx.QueryRow("SELECT id FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?", titleID, number).Scan(&partID); errors.Is(err, sql.ErrNoRows) {
			return library.ErrNoSuchSeason
		} else if err != nil {
			return err
		}
		ts, who := database.FormatTime(s.Clock()), library.ActorText(by)
		if keep {
			if err := wakeShowTx(tx, &t, ts, who); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE id = ?", keep, ts, who, partID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE items SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE part_id = ?", keep, ts, who, partID); err != nil {
			return err
		}
		if !keep {
			return sleepShowTx(tx, titleID, 0, ts, who)
		}
		return nil
	}))
	if err != nil {
		return err
	}
	word := map[bool]string{true: "on", false: "off"}[keep]
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: fmt.Sprintf("%s season %d: Keep up to date %s", t.Name, number, word), Data: map[string]any{"season": number, "keep_up_to_date": keep},
		GroupKey: library.GroupKey(titleID)})
	return nil
}
