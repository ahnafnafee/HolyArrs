package requests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Simkl lists: a simkl_list is one status of the Simkl list of the
// person who saved it, read with that person's own Simkl sign-in. Simkl's
// custom lists need a paid account and are not read; nothing is written
// back to Simkl.

// SimklStatuses are the Simkl list statuses a simkl_list can read.
var SimklStatuses = []string{"watching", "plantowatch", "hold", "completed", "dropped"}

// errSimklUnchanged: nothing on the Simkl list changed since the last read.
var errSimklUnchanged = errors.New("the Simkl list did not change")

// ErrNoSimklSignIn: the person who saved a Simkl list has no Simkl sign-in.
var ErrNoSimklSignIn = errors.New("the person who saved this list is not signed in with Simkl; they sign in under My account")

func simklStatus(ref string) bool {
	for _, s := range SimklStatuses {
		if ref == s {
			return true
		}
	}
	return false
}

// simklListItems is Simkl's all-items answer for one status.
type simklListItems struct {
	Movies []simklListItem `json:"movies"`
	Shows  []simklListItem `json:"shows"`
	Anime  []simklListItem `json:"anime"`
}

type simklListItem struct {
	Movie *simklListTitle `json:"movie"`
	Show  *simklListTitle `json:"show"`
}

type simklListTitle struct {
	Title string `json:"title"`
	IDs   struct {
		TMDB any    `json:"tmdb"`
		TVDB any    `json:"tvdb"`
		IMDB string `json:"imdb"`
	} `json:"ids"`
}

func simklID(v any) string {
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

// simklMaxTries is how many syncs try a title that fails to add: a week of
// them at the shortest time between syncs, so a weekly limit has opened again.
const simklMaxTries = 28

// simklRetry goes before a read's key, for the titles of it to try again.
const simklRetry = "retry:"

// simklFailed is a title that failed to add, as it is kept for the next sync.
type simklFailed struct {
	TMDB  string `json:"tmdb,omitempty"`
	IMDB  string `json:"imdb,omitempty"`
	TVDB  string `json:"tvdb,omitempty"`
	Name  string `json:"name,omitempty"`
	Tries int    `json:"tries,omitempty"`
}

func (f simklFailed) entry() entry {
	return entry{tmdb: f.TMDB, imdb: f.IMDB, tvdb: f.TVDB, name: f.Name, tries: f.Tries}
}

// same says o is the same title.
func (e entry) same(o entry) bool {
	return (e.tmdb != "" && e.tmdb == o.tmdb) || (e.imdb != "" && e.imdb == o.imdb) || (e.tvdb != "" && e.tvdb == o.tvdb)
}

// fetchSimkl reads a Simkl list. Simkl's activities come first; for each
// kind (movies; shows and anime for a show list) whose list changed, the
// items of the status, one kind after another. The first read of a kind is
// whole; later reads ask only for what changed since (date_from), so a
// list that did not change asks Simkl for nothing but the activities.
//
// Titles that failed to add at an earlier sync come with it while they are
// still on the list. Only those are tried again: adding from the whole list
// would bring back titles people removed since. The stamps it answers, by the
// key of each read, are for keepSimkl, once the titles are added.
func (s *OutsideLists) fetchSimkl(ctx context.Context, l domain.OutsideList) ([]entry, map[string]string, error) {
	if s.SimklAuth == nil || s.SimklAuth.ClientID(ctx) == "" {
		return nil, nil, errors.New("add your Simkl app's client id under Settings › Lists & Tracking first")
	}
	if l.UpdatedBy.Kind != "user" || !s.SimklAuth.SignedIn(ctx, l.UpdatedBy.ID) {
		return nil, nil, ErrNoSimklSignIn
	}
	person := l.UpdatedBy.ID
	act, err := s.SimklAuth.Activities(ctx, person)
	if err != nil {
		return nil, nil, err
	}
	kinds := []string{"movies"}
	if l.TitleKind == "show" {
		kinds = []string{"shows", "anime"}
	}
	var out []entry
	marks := map[string]string{}
	changed := false
	for _, kind := range kinds {
		// The status is part of the key: a list moved to another status is
		// read whole again, not only from the old status's last read.
		key := "list:" + strconv.FormatInt(l.ID, 10) + ":" + l.Ref + ":" + kind
		stamp, seen := act.Stamp(kind, l.Ref), s.SimklAuth.Seen(ctx, person, key)
		read := seen == "" || seen != stamp
		var again []simklFailed
		_ = json.Unmarshal([]byte(s.SimklAuth.Seen(ctx, person, simklRetry+key)), &again)
		if !read && len(again) == 0 {
			continue // nothing changed since the last read
		}
		changed = true
		var es, on []entry
		if read {
			es, err = s.readSimkl(ctx, l, kind, seen)
		}
		again = slices.DeleteFunc(again, func(f simklFailed) bool { return slices.ContainsFunc(es, f.entry().same) })
		if err == nil && len(again) > 0 {
			// What changed does not name the titles taken off the list, so
			// the whole list is read to see which failed ones are still on it.
			on, err = s.readSimkl(ctx, l, kind, "")
		}
		if errors.Is(err, metadata.ErrNotFound) {
			err = nil // nothing is marked: it is asked for again at the next sync
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, f := range again {
			if slices.ContainsFunc(on, f.entry().same) {
				es = append(es, f.entry())
			}
		}
		for _, e := range es {
			e.read = key
			out = append(out, e)
		}
		marks[key] = stamp
	}
	if !changed {
		return nil, nil, errSimklUnchanged
	}
	return out, marks, nil
}

// readSimkl reads one kind of a Simkl list: whole, or only what changed
// after since.
func (s *OutsideLists) readSimkl(ctx context.Context, l domain.OutsideList, kind, since string) ([]entry, error) {
	var items simklListItems
	path := metadata.SimklQuery("/sync/all-items/"+kind+"/"+l.Ref+"?extended=ids_only", since)
	if err := s.SimklAuth.Read(ctx, l.UpdatedBy.ID, path, &items); err != nil {
		return nil, err
	}
	var out []entry
	for _, it := range append(append(items.Movies, items.Shows...), items.Anime...) {
		t := it.Movie
		if l.TitleKind == "show" {
			t = it.Show
		}
		if t == nil {
			continue
		}
		e := entry{tmdb: simklID(t.IDs.TMDB), imdb: t.IDs.IMDB, tvdb: simklID(t.IDs.TVDB), name: t.Title}
		if e.tmdb == "" && e.imdb == "" && e.tvdb == "" {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// keepSimkl marks a Simkl list read, once its titles were added, and keeps
// the ones that failed for the next sync. Both are saved together, also when
// the sync was stopped halfway: the rest of its titles failed then, which
// does not count as a try.
func (s *OutsideLists) keepSimkl(ctx context.Context, l domain.OutsideList, marks map[string]string, failed []entry) error {
	if len(marks) == 0 {
		return nil
	}
	again := map[string][]simklFailed{}
	for _, e := range failed {
		if ctx.Err() == nil {
			e.tries++
		}
		if e.tries < simklMaxTries {
			again[e.read] = append(again[e.read], simklFailed{e.tmdb, e.imdb, e.tvdb, e.name, e.tries})
		}
	}
	seen := map[string]any{}
	for key, stamp := range marks {
		seen[key], seen[simklRetry+key] = stamp, nil
		if len(again[key]) > 0 {
			raw, err := json.Marshal(again[key])
			if err != nil {
				return err
			}
			seen[simklRetry+key] = string(raw)
		}
	}
	return s.SimklAuth.Mark(context.WithoutCancel(ctx), l.UpdatedBy.ID, seen)
}
