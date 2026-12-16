package requests

import (
	"context"
	"errors"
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

// fetchSimkl reads a Simkl list: Simkl's activities first, then, for each
// kind (movies; shows and anime for a show list) whose list changed, the
// items of the status, one kind after another. The first read of a kind is
// whole; later reads ask only for what changed since (date_from), so a
// list that did not change asks Simkl for nothing but the activities.
func (s *OutsideLists) fetchSimkl(ctx context.Context, l domain.OutsideList) ([]entry, error) {
	if s.SimklAuth == nil || s.SimklAuth.ClientID(ctx) == "" {
		return nil, errors.New("add your Simkl app's client id under Settings › Lists & Tracking first")
	}
	if l.UpdatedBy.Kind != "user" || !s.SimklAuth.SignedIn(ctx, l.UpdatedBy.ID) {
		return nil, ErrNoSimklSignIn
	}
	person := l.UpdatedBy.ID
	act, err := s.SimklAuth.Activities(ctx, person)
	if err != nil {
		return nil, err
	}
	kinds := []string{"movies"}
	if l.TitleKind == "show" {
		kinds = []string{"shows", "anime"}
	}
	var out []entry
	changed := false
	for _, kind := range kinds {
		// The status is part of the key: a list moved to another status is
		// read whole again, not only from the old status's last read.
		key := "list:" + strconv.FormatInt(l.ID, 10) + ":" + l.Ref + ":" + kind
		stamp, seen := act.Stamp(kind, l.Ref), s.SimklAuth.Seen(ctx, person, key)
		if seen != "" && seen == stamp {
			continue // nothing changed since the last read
		}
		changed = true
		var items simklListItems
		path := metadata.SimklQuery("/sync/all-items/"+kind+"/"+l.Ref+"?extended=ids_only", seen)
		err := s.SimklAuth.Read(ctx, person, path, &items)
		if errors.Is(err, metadata.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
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
		if err := s.SimklAuth.Mark(ctx, person, key, stamp); err != nil {
			return nil, err
		}
	}
	if !changed {
		return nil, errSimklUnchanged
	}
	return out, nil
}
