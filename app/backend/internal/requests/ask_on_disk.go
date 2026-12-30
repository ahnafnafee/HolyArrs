package requests

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// What a show ask still has to bring: what the Library neither has on disk
// nor is getting.

// notKept lists which of the wanted seasons (empty: the whole show, every
// season but specials) a show in the Library neither keeps up to date nor
// holds on disk in the ask's copy (versionID; 0 counts no file). The whole
// show includes a season only the show's source lists so far (sh), when
// approving brings it: the show is off and takes new seasons. A season
// switched on whose missing episodes are off is not kept. One still airing is
// asked for, so approving brings its later episodes. In a look-only folder,
// where nothing is ever fetched, its aired episodes are enough, and a
// whole-show ask leaves out seasons with nothing aired once one is on disk.
func notKept(ctx context.Context, db querier, titleID, versionID int64, want []int, sh metadata.Show, now time.Time) ([]int, error) {
	whole := len(want) == 0
	if whole {
		var err error
		if want, err = regularSeasons(ctx, db, titleID); err != nil {
			return nil, err
		}
	}
	var showKeep, takesNew bool
	var source string
	if err := db.QueryRowContext(ctx, notKeptSQL, titleID).Scan(&showKeep, &takesNew, &source); err != nil {
		return nil, err
	}
	lookOnly := mediafiles.VersionLookOnly(ctx, db, versionID)
	if whole && !showKeep && takesNew && source == sh.Source && !lookOnly {
		for _, se := range sh.Seasons {
			if se.Number > 0 {
				want = widen(want, []int{se.Number})
			}
		}
	}
	out, notOut, onDiskSeasons := []int{}, []int{}, 0
	for _, n := range want {
		var keep bool
		err := db.QueryRowContext(ctx, notKeptSQL2, titleID, n).Scan(&keep)
		if errors.Is(err, sql.ErrNoRows) {
			// A season the Library does not know yet (the next refresh adds
			// it) is asked for.
			out = append(out, n)
			continue
		}
		if err != nil {
			return nil, err
		}
		c, err := onDisk(ctx, db, ownedSeasonSQL, versionID, now, titleID, n)
		switch {
		case err != nil:
			return nil, err
		case showKeep && keep && c.off == 0:
			// HolyArrs is getting all of it.
		case c.held(lookOnly):
			onDiskSeasons++
		case whole && c.notOut():
			notOut = append(notOut, n)
		default:
			out = append(out, n)
		}
	}
	if len(notOut) == 0 {
		return out, nil
	}
	if onDiskSeasons > 0 && lookOnly {
		return out, nil
	}
	return widen(out, notOut), nil
}

// onDiskCount is what ownedSeasonSQL and ownedEpisodeSQL count: episodes
// with a file, then those without one that aired and that have not (or have
// no air date), and those of a show not ended that aired within stillAiring.
// off counts those without a file whose own Keep up to date is off.
type onDiskCount struct{ in, missing, later, recent, off int }

// held: every listed episode has a file and no more are due soon. In a
// look-only folder the aired ones are enough, as no request can bring the
// rest.
func (c onDiskCount) held(lookOnly bool) bool {
	return c.in > 0 && c.missing == 0 && (lookOnly || c.later+c.recent == 0)
}

// notOut: nothing has aired, and nothing is on disk.
func (c onDiskCount) notOut() bool { return c.in == 0 && c.missing == 0 }

// onDisk reads ownedSeasonSQL or ownedEpisodeSQL for the Version versionID
// (0: no copy, so no files).
func onDisk(ctx context.Context, db querier, q string, versionID int64, now time.Time, where ...any) (onDiskCount, error) {
	var c onDiskCount
	at := database.FormatTime(now)
	err := db.QueryRowContext(ctx, q, append([]any{at, at, database.FormatTime(now.Add(-stillAiring)), at, versionID}, where...)...).Scan(&c.in, &c.missing, &c.later, &c.recent, &c.off)
	return c, err
}

// holdsAll says whether the Version versionID holds every season and
// episode asked for. For the whole show (both empty) a season with nothing
// out or on disk yet is passed over, so long as one season is held.
func holdsAll(ctx context.Context, db querier, titleID, versionID int64, seasons []int, eps []domain.AskEpisodes, now time.Time) (bool, error) {
	whole := len(seasons) == 0 && len(eps) == 0
	if whole {
		var err error
		if seasons, err = regularSeasons(ctx, db, titleID); err != nil {
			return false, err
		}
	}
	lookOnly, held := mediafiles.VersionLookOnly(ctx, db, versionID), 0
	for _, n := range seasons {
		c, err := onDisk(ctx, db, ownedSeasonSQL, versionID, now, titleID, n)
		switch {
		case err != nil:
			return false, err
		case c.held(lookOnly):
			held++
		case whole && c.notOut():
			// Nothing of it is out or on disk yet.
		default:
			return false, nil
		}
	}
	for _, e := range eps {
		for _, n := range e.Episodes {
			if ok, err := holdsEpisode(ctx, db, versionID, now, titleID, e.Season, n); err != nil || !ok {
				return false, err
			}
			held++
		}
	}
	return held > 0, nil
}

// holdsEpisode says whether the Version versionID has a file for an
// episode of a show, whenever it airs.
func holdsEpisode(ctx context.Context, db querier, versionID int64, now time.Time, titleID int64, season, episode int) (bool, error) {
	c, err := onDisk(ctx, db, ownedEpisodeSQL, versionID, now, titleID, season, episode)
	return c.in > 0, err
}

// switchedOff says whether the show, or any of these seasons and episodes
// it lacks, has Keep up to date off. One the Library does not know yet is
// not off: the next refresh adds it.
func switchedOff(ctx context.Context, db querier, titleID int64, seasons []int, eps []domain.AskEpisodes) (bool, error) {
	all := slices.Clone(eps)
	for _, n := range seasons {
		all = append(all, domain.AskEpisodes{Season: n, Episodes: []int{-1}}) // no episode: a season known and still missing is off
	}
	for _, e := range all {
		for _, n := range e.Episodes {
			var off bool
			if err := db.QueryRowContext(ctx, switchedOffSQL, n, e.Season, titleID).Scan(&off); err != nil || off {
				return off, err
			}
		}
	}
	return false, nil
}
