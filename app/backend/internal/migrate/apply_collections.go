package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/movies"
)

var errNeverAddFailed = errors.New("part of the Never-add list failed, so Keep complete could add a movie you excluded; import again")

// collectionsHere is what this server has for the Movie collections group.
type collectionsHere struct {
	rows map[string]movies.MovieCollection // with a movie here, by source id
	// movies are the TMDB ids Keep complete never adds: true for those that
	// are in the Library through this import's Titles.
	movies map[string]bool
}

// collectionsNow reads collectionsHere from the Library and this run's lines,
// so a dry run counts what the import would bring.
func (r *run) collectionsNow() (*collectionsHere, error) {
	h := &collectionsHere{rows: map[string]movies.MovieCollection{}, movies: map[string]bool{}}
	rows, err := movies.ListCollections(r.ctx, r.m.Store.Read())
	if err != nil {
		return nil, err
	}
	for _, c := range rows {
		h.rows[c.SourceID] = c
	}
	ids, err := library.MoviesNotAdded(r.ctx, r.m.Store.Read())
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		h.movies[id] = false
	}
	for _, l := range r.rep.Lines {
		switch l.Result {
		case ResSkipped, ResNotFound:
			continue
		case ResFailed:
			if l.Group == GroupNeverAdd {
				return nil, errNeverAddFailed
			}
			continue
		}
		if id, ok := strings.CutPrefix(l.Key, "title:movie:tmdb:"); ok {
			h.movies[id] = true
		} else if id, ok := strings.CutPrefix(l.Key, "never_add:movie:tmdb:"); ok && !h.movies[id] {
			h.movies[id] = false
		}
	}
	return h, nil
}

// collection turns Keep complete on for a collection with a movie here. One
// without stays off: a movie added later would bring the rest unasked. So
// does one with a movie that stayed in Radarr: it would be downloaded again. One
// already on is left on, with a warning.
func (r *run) collection(it Item) (string, string) {
	if r.collections == nil {
		h, err := r.collectionsNow()
		if err != nil {
			return ResFailed, err.Error()
		}
		r.collections = h
	}
	id := it.Collection.SourceID
	c, here := r.collections.rows[id]
	var left []string
	for _, m := range it.Collection.Movies {
		came, known := r.collections.movies[m.TMDB]
		here = here || r.dry && came
		if !known {
			left = append(left, m.Name)
		}
	}
	names := strings.Join(left[:min(3, len(left))], ", ")
	if len(left) > 3 {
		names += "…"
	}
	_, before := r.made(it.Key)
	switch n := len(left); {
	case c.KeepComplete && n > 0:
		return ResSkipped, fmt.Sprintf("%d of its movies stayed in Radarr (%s), and Keep complete is already on, so it could download them again: bring them over and import again; to turn it off, ", n, names) + whereNote
	case before:
		return ResAlready, "imported before"
	case c.KeepComplete:
		return ResAlready, "Keep complete is already on"
	case !here:
		return ResSkipped, "none of its movies are in the Library, so there is nothing to keep complete; import again once one is"
	case n > 0:
		return ResSkipped, fmt.Sprintf("%d of its movies stayed in Radarr (%s), so Keep complete could download them again: bring them over and import again; to turn it on yourself, ", n, names) + whereNote
	case r.dry:
		return ResChange, it.Detail
	}
	err := movies.SetKeepComplete(r.ctx, r.m.Library, c.ID, true, func(tx *sql.Tx) error {
		return r.markTx(tx, it.Key, "collection", c.ID, "", id)
	})
	return result(err, ResChanged, it.Detail)
}

// undoCollection turns Keep complete off again, unless it is off already or
// the row holds another collection now.
func (m *Mover) undoCollection(ctx context.Context, x madeRow) (string, string) {
	c, err := movies.CollectionDetails(ctx, m.Store.Read(), x.row)
	switch {
	case errors.Is(err, movies.ErrCollectionNotFound):
		return ResKept, "already gone"
	case err != nil:
		return ResFailed, err.Error()
	case c.SourceID != x.after:
		return ResKept, keptReplaced
	case !c.KeepComplete:
		return ResKept, keptChanged
	}
	return result(movies.SetKeepComplete(ctx, m.Library, x.row, false), ResRemoved, "Keep complete is off again")
}
