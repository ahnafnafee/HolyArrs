package migrate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// movieIDs is what this import knows about movies whose TMDB id changed.
type movieIDs struct {
	// now is the id TMDB has today by the old app's id, "" for a movie it no
	// longer has; only ids that changed are in it.
	now map[string]string
	// planned are the TMDB ids of the movies in this import.
	planned map[string]bool
	// last says the line waits until the other movies are in (or not):
	// TMDB merged it into one of them. lastTurn is when it no longer waits.
	last, lastTurn bool
}

// mergedNote ends the line of a movie TMDB merged into another one.
const mergedNote = "; TMDB merged this entry into another"

// alwaysThere is a movie TMDB always has (The Matrix).
const alwaysThere = "603"

// planMovie counts a planned movie by its folder and its id.
func (r *run) planMovie(t *TitlePlan) {
	if t == nil || t.Kind != "movie" {
		return
	}
	r.movieFolders[strings.ToLower(t.Folder)]++
	if r.ids.planned == nil {
		r.ids.planned = map[string]bool{}
	}
	r.ids.planned[strings.TrimPrefix(t.ID, "tmdb:")] = true
}

// tmdbNow is the TMDB id a movie of the old app has today.
func (r *run) tmdbNow(old string) string {
	if now := r.ids.now[old]; now != "" {
		return now
	}
	return old
}

// idChanged says TMDB merged the movie into another one. When that one is here
// with files of its own, what the old app recorded is about other files.
func (r *run) idChanged(t *TitlePlan) bool {
	return r.ids.now[strings.TrimPrefix(t.ID, "tmdb:")] != ""
}

// movieGone says TMDB no longer has the movie of the old app's id.
func (r *run) movieGone(old string) bool {
	now, changed := r.ids.now[old]
	return changed && now == ""
}

func (r *run) keepMovieID(old, now string) {
	if r.ids.now == nil {
		r.ids.now = map[string]string{}
	}
	r.ids.now[old] = now
}

// movieHere finds the title of a movie under the id TMDB has for it now, or
// the one an earlier import brought in under the old app's id.
func (r *run) movieHere(old string) int64 {
	if now := r.ids.now[old]; now != "" {
		id, _ := library.TitleByTMDB(r.ctx, r.m.Store.Read(), now)
		return id
	}
	id, _ := r.made("title:movie:tmdb:" + old)
	return id
}

// checkMovie looks a movie up before it is added. TMDB removes movies and
// merges duplicates while the old app goes on listing the id it saw once.
// done is true when that settles the line: the movie is gone, it is here or
// comes in under the id it was merged into, or it could not be asked about.
func (r *run) checkMovie(it Item, noFiles bool) (res, detail string, done bool) {
	t := it.Title
	md := r.m.Library.Metadata
	if md == nil {
		return "", "", false
	}
	old := strings.TrimPrefix(t.ID, "tmdb:")
	m, err := md.Movie(r.ctx, "tmdb:"+old)
	if errors.Is(err, metadata.ErrNotFound) {
		if m, err = r.movieByIMDb(old, t.IDs["imdb"]); errors.Is(err, metadata.ErrNotFound) {
			res, detail = r.goneMovie(it, t)
			return res, detail, true
		} else if err != nil {
			// Not asking Adopt: it would only read "no such movie" for the
			// old id again, and never wait for the server.
			r.deferred = library.AdoptWaitable(err)
			return ResFailed, err.Error(), true
		}
	}
	if err != nil {
		// Adopt asks again and waits for a server that is away.
		r.deferred = noFiles && library.AdoptWaitable(err)
		return ResFailed, fmt.Sprintf("TMDB %s: %v", old, err), noFiles
	}
	now := m.IDs["tmdb"]
	if now == "" || now == old {
		return "", "", false
	}
	r.keepMovieID(old, now)
	if r.titleHere(t) != 0 {
		// The movie is in the Library under its own id: nothing of it is
		// this import's to change or to undo.
		res, detail = r.title(it)
		return res, detail + mergedNote, true
	}
	if r.ids.planned[now] && !r.ids.lastTurn {
		// The entry TMDB has now goes first, with its own folder. Once it had
		// its turn this one adds what it still can, or takes its place when
		// that one was left out.
		r.ids.last = true
		return ResFailed, "the import was stopped before this", true
	}
	return "", "", false
}

// movieByIMDb asks about a movie TMDB does not know by the old app's id: once
// more past the kept answers, then by the IMDb id the old app kept, which
// names the movie that survived a merge. ErrNotFound means it is really
// gone: a server that knows no movie at all right now is away, not right, so
// the answers count only when both are the same after it proved it works.
func (r *run) movieByIMDb(old, imdb string) (metadata.Movie, error) {
	md, ctx := r.m.Library.Metadata, metadata.NoCache(r.ctx)
	ask := func() (metadata.Movie, error) {
		m, err := md.Movie(ctx, "tmdb:"+old)
		if errors.Is(err, metadata.ErrNotFound) && imdb != "" {
			m, err = md.Movie(ctx, "imdb:"+imdb)
		}
		return m, err
	}
	m, err := ask()
	if errors.Is(err, metadata.ErrNotFound) {
		if _, e := md.Movie(ctx, "tmdb:"+alwaysThere); e != nil {
			return metadata.Movie{}, fmt.Errorf("TMDB %s: the metadata server knows no movie right now (%v): %w", old, e, metadata.ErrServiceUnavailable)
		}
		m, err = ask()
	}
	if err != nil {
		return metadata.Movie{}, fmt.Errorf("TMDB %s: %w", old, err)
	}
	return m, nil
}

// askedMovie finds the movie a request of the old app is for, also when an
// earlier import brought it in under another id, and the TMDB id it has now.
func (r *run) askedMovie(old string) (int64, string) {
	tmdb, db := r.tmdbNow(old), r.m.Store.Read()
	id, _ := library.TitleByTMDB(r.ctx, db, tmdb)
	if id == 0 && old != "" {
		if id = r.movieHere(old); id != 0 {
			tmdb = titleTMDB(r.ctx, db, id)
		}
	}
	return id, tmdb
}

// goneMovie puts a movie TMDB no longer lists on the Not imported list with
// the reason, rather than failing it: nothing here can add it, and a failed
// line would keep the old apps' keys for good. Its folder needs no attention:
// nothing came over.
func (r *run) goneMovie(it Item, t *TitlePlan) (string, string) {
	old := strings.TrimPrefix(t.ID, "tmdb:")
	r.keepMovieID(old, "")
	why := "TMDB has no movie with id " + old
	if t.IDs["imdb"] != "" {
		why += " or IMDb id " + t.IDs["imdb"]
	}
	why += " any more, so there is nothing to add; it stays in the old app"
	r.attn, r.attnFolder = "", ""
	r.rep.NotMoved = append(r.rep.NotMoved, NotMoved{Group: GroupTitles, From: it.From, What: it.Name, Why: why})
	return ResSkipped, "left behind: " + why
}
