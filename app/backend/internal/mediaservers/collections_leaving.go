package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Jellyfin and Emby show Leaving soon as a collection of that name. HolyArrs
// takes out only the items it put in, and never deletes the collection:
// that is the same call that deletes media.

// collectionBatch is how many item ids one collection call carries, so the
// address stays short.
const collectionBatch = 50

// leavingCollection makes the Leaving soon collection of one server hold
// every copy of the titles in want. An item already in it is somebody's own
// and is left alone; one taken out by hand is not put back.
func (l *Linker) leavingCollection(ctx context.Context, m domain.MediaServer, want map[int64]bool) error {
	put, err := leavingItems(ctx, l.Store.Read(), m.ID)
	if err != nil {
		return err
	}
	if len(want) == 0 && len(put) == 0 {
		return nil
	}
	box, err := l.leavingBox(ctx, m)
	if err != nil {
		return err
	}
	in := map[string]bool{}
	if box != "" {
		items, err := l.leavingMembers(ctx, m, box)
		if err != nil {
			return err
		}
		for _, it := range items {
			in[strings.ToLower(it.ID)] = true
		}
	}

	// An add that was sent but never answered: ours if it is in the
	// collection, else it is sent again.
	for item, title := range put {
		id, sent := strings.CutPrefix(item, leavingSent)
		if !sent {
			continue
		}
		delete(put, item)
		if in[id] {
			if err := markLabels(ctx, l.Store, m.ID, title, []string{leavingItem + id}, time.Now().UTC()); err != nil {
				return err
			}
			put[id] = title
		}
		if err := unmarkLabel(ctx, l.Store, m.ID, title, leavingItem+item); err != nil {
			return err
		}
	}

	var out []string
	gone := map[string]int64{} // records to forget: item -> title
	for item, title := range put {
		switch {
		case box == "": // the collection was deleted: start over
			gone[item] = title
			delete(put, item)
		case !want[title]:
			gone[item] = title
			if in[item] {
				out = append(out, item)
			}
		}
	}
	slices.Sort(out)
	for ids := range slices.Chunk(out, collectionBatch) {
		if _, err := l.do(ctx, m, http.MethodDelete, collectionItems(box, ids), nil); err != nil {
			return err
		}
	}
	for item, title := range gone {
		if err := unmarkLabel(ctx, l.Store, m.ID, title, leavingItem+item); err != nil {
			return err
		}
	}
	if len(want) == 0 {
		return nil
	}

	keys, err := mediafiles.TitlesBySourceID(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var add []string
	titleOf := map[string]int64{}
	if err := l.jellyCopies(ctx, m, keys, func(item string, title int64) {
		item = strings.ToLower(item)
		if _, done := put[item]; want[title] && !done && !in[item] && titleOf[item] == 0 {
			titleOf[item] = title
			add = append(add, item)
		}
	}); err != nil {
		return err
	}
	slices.Sort(add)
	for ids := range slices.Chunk(add, collectionBatch) {
		// Noted before the call, so a lost answer cannot make our own items
		// look like somebody else's.
		for _, item := range ids {
			if err := markLabels(ctx, l.Store, m.ID, titleOf[item], []string{leavingItem + leavingSent + item}, time.Now().UTC()); err != nil {
				return err
			}
		}
		if box == "" {
			// A new collection is made with its first items (Emby needs one).
			box, err = l.makeLeavingBox(ctx, m, ids)
		} else {
			_, err = l.do(ctx, m, http.MethodPost, collectionItems(box, ids), nil)
		}
		if err != nil {
			return err
		}
		for _, item := range ids {
			if err := markLabels(ctx, l.Store, m.ID, titleOf[item], []string{leavingItem + item}, time.Now().UTC()); err != nil {
				return err
			}
			if err := unmarkLabel(ctx, l.Store, m.ID, titleOf[item], leavingItem+leavingSent+item); err != nil {
				return err
			}
		}
	}
	return nil
}

// leavingMembers lists the movies and shows in the collection. Recursive:
// without it Jellyfin lists a collection as empty to an API key, which
// belongs to no user. No user either: Emby then lists a show's episodes too.
func (l *Linker) leavingMembers(ctx context.Context, m domain.MediaServer, box string) ([]jellyEntry, error) {
	return l.jellyList(ctx, m, "Recursive=true&IncludeItemTypes=Movie,Series&ParentId="+url.QueryEscape(box))
}

func collectionItems(box string, ids []string) string {
	return "/Collections/" + url.PathEscape(box) + "/Items?Ids=" + url.QueryEscape(strings.Join(ids, ","))
}

// jellyEntry is one item of a Jellyfin or Emby list.
type jellyEntry struct {
	ID          string            `json:"Id"`
	Name        string            `json:"Name"`
	Type        string            `json:"Type"`
	ProviderIDs map[string]string `json:"ProviderIds"`
}

// jellyList reads one list of items, a page at a time.
func (l *Linker) jellyList(ctx context.Context, m domain.MediaServer, query string) ([]jellyEntry, error) {
	var out []jellyEntry
	for start := 0; ; start += watchPage {
		b, err := l.do(ctx, m, http.MethodGet, "/Items?"+query+"&CollapseBoxSetItems=false&EnableImages=false&EnableUserData=false"+
			"&StartIndex="+strconv.Itoa(start)+"&Limit="+strconv.Itoa(watchPage), nil)
		if err != nil {
			return nil, err
		}
		var r struct{ Items []jellyEntry }
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, errors.New("the server's answer was not an item list")
		}
		out = append(out, r.Items...)
		if len(r.Items) < watchPage {
			return out, nil
		}
	}
}

// jellyCopies calls each for every movie and show on the server matched to a
// Library title.
func (l *Linker) jellyCopies(ctx context.Context, m domain.MediaServer, keys map[string]int64, each func(item string, title int64)) error {
	items, err := l.jellyList(ctx, m, "Recursive=true&IncludeItemTypes=Movie,Series&Fields=ProviderIds")
	if err != nil {
		return err
	}
	for _, it := range items {
		if title := jellyTitle(it, keys); title != 0 {
			each(it.ID, title)
		}
	}
	return nil
}

// jellyTitle is the Library title a Jellyfin or Emby movie or show is, or 0.
func jellyTitle(it jellyEntry, keys map[string]int64) int64 {
	kind := "movie"
	if it.Type == "Series" {
		kind = "show"
	}
	return titleOfIDs(kind, jellyIDs(it.ProviderIDs), keys)
}

// titleOfIDs is the Library title that ids (tvdb:1, tmdb:2, imdb:tt3) name, or
// 0. When they name two, the tvdb id decides, then the tmdb id, on every read.
func titleOfIDs(kind string, ids []string, keys map[string]int64) int64 {
	title, by := int64(0), ""
	for _, id := range ids {
		if t := keys[kind+"|"+id]; t != 0 && id > by {
			title, by = t, id
		}
	}
	return title
}

// leavingBox is the id of the Leaving soon collection, "" when there is none.
func (l *Linker) leavingBox(ctx context.Context, m domain.MediaServer) (string, error) {
	boxes, err := l.jellyList(ctx, m, "Recursive=true&IncludeItemTypes=BoxSet")
	if err != nil {
		return "", err
	}
	for _, b := range boxes {
		if strings.EqualFold(strings.TrimSpace(b.Name), leavingLabelText) {
			return b.ID, nil
		}
	}
	return "", nil
}

func (l *Linker) makeLeavingBox(ctx context.Context, m domain.MediaServer, ids []string) (string, error) {
	b, err := l.do(ctx, m, http.MethodPost, "/Collections?IsLocked=true&Name="+url.QueryEscape(leavingLabelText)+"&Ids="+url.QueryEscape(strings.Join(ids, ",")), nil)
	if err != nil {
		return "", err
	}
	var r struct {
		ID string `json:"Id"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.ID == "" {
		return "", errors.New("the server's answer was not a new collection")
	}
	return r.ID, nil
}
