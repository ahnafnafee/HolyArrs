package mediaservers

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// simklItem is one movie or show in Simkl's all-items answer.
type simklItem struct {
	LastWatchedAt string `json:"last_watched_at"`
	Movie         *struct {
		IDs simklIDs `json:"ids"`
	} `json:"movie"`
	Show *struct {
		IDs simklIDs `json:"ids"`
	} `json:"show"`
	Seasons []struct {
		Number   int `json:"number"`
		Episodes []struct {
			Number    int    `json:"number"`
			WatchedAt string `json:"watched_at"`
		} `json:"episodes"`
	} `json:"seasons"`
}

// simklIDs are a Simkl title's ids; Simkl may send TMDB and TVDB as text
// or numbers.
type simklIDs struct {
	TMDB any    `json:"tmdb"`
	TVDB any    `json:"tvdb"`
	IMDB string `json:"imdb"`
}

func anyID(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x > 0 {
			return strconv.FormatInt(int64(x), 10)
		}
	}
	return ""
}

// title finds the Library title of kind with one of the ids.
func (ids simklIDs) title(keys map[string]int64, kind string) int64 {
	for _, k := range []struct{ name, v string }{{"tmdb", anyID(ids.TMDB)}, {"tvdb", anyID(ids.TVDB)}, {"imdb", ids.IMDB}} {
		if k.v == "" {
			continue
		}
		if id := keys[kind+"|"+k.name+":"+k.v]; id != 0 {
			return id
		}
	}
	return 0
}

// simklAll is Simkl's all-items answer.
type simklAll struct {
	Movies []simklItem `json:"movies"`
	Shows  []simklItem `json:"shows"`
	Anime  []simklItem `json:"anime"`
}

// readSimklHistory reads what person marked watched on Simkl (completed
// movies, and each watched episode with its date) and keeps it as their
// own rows, a whole pass at a time. Simkl's activities are read first; when
// nothing changed since the last whole pass, Simkl is asked nothing more.
// Kinds are read one after another. A sign-in Simkl ended drops the rows.
func (l *Linker) readSimklHistory(ctx context.Context, person int64, keys map[string]int64) error {
	act, err := l.Simkl.Activities(ctx, person)
	if errors.Is(err, metadata.ErrSimklSignedOut) {
		return errors.Join(err, clearSimklWatchState(ctx, l.Store, person))
	}
	if err != nil {
		return err
	}
	stamp := act.Stamp("movies", "") + "|" + act.Stamp("shows", "") + "|" + act.Stamp("anime", "")
	if seen := simklHistorySeen(ctx, l.Store.Read(), person); seen != "" && seen == stamp {
		return nil
	}
	p := newWatchPass()
	var movies simklAll
	if err := l.Simkl.Read(ctx, person, "/sync/all-items/movies/completed?extended=ids_only", &movies); err != nil && !errors.Is(err, metadata.ErrNotFound) {
		return err
	}
	for _, it := range movies.Movies {
		if it.Movie == nil {
			continue
		}
		if id := it.Movie.IDs.title(keys, "movie"); id != 0 {
			p.add("", id, 0, 0, 1, traktTime(it.LastWatchedAt))
		}
	}
	for _, kind := range []string{"shows", "anime"} {
		var all simklAll
		err := l.Simkl.Read(ctx, person, "/sync/all-items/"+kind+"?extended=full&episode_watched_at=yes", &all)
		if errors.Is(err, metadata.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		for _, it := range append(all.Shows, all.Anime...) {
			if it.Show == nil {
				continue
			}
			id := it.Show.IDs.title(keys, "show")
			if id == 0 {
				continue
			}
			for _, s := range it.Seasons {
				for _, e := range s.Episodes {
					if e.Number > 0 && e.WatchedAt != "" {
						p.add("", id, s.Number, e.Number, 1, traktTime(e.WatchedAt))
					}
				}
			}
		}
	}
	return replaceSimklWatchState(ctx, l.Store, person, p.list(), stamp, time.Now().UTC())
}
