package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The clean-up rules' "in a collection" condition: a collection somebody
// made on a media server, such as "Ask for deletion". HolyArrs only reads it.

// CollectionTitles lists the Library titles in a collection of this name on
// any switched-on media server. When a server cannot be read it still
// answers with what the others hold, together with the error.
func (l *Linker) CollectionTitles(ctx context.Context, name string) (map[int64]bool, error) {
	out := map[int64]bool{}
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return out, err
	}
	keys, err := mediafiles.TitlesBySourceID(ctx, l.Store.Read())
	if err != nil {
		return out, err
	}
	name = strings.TrimSpace(name)
	var errs []error
	for _, m := range ms {
		var read func(context.Context, domain.MediaServer, string, map[string]int64, map[int64]bool) error
		switch m.Kind {
		case "plex":
			read = l.plexCollection
		case "jellyfin", "emby":
			read = l.jellyCollection
		case "silo":
			read = l.siloCollection
		}
		if read == nil || m.TokenSecretID == nil {
			continue
		}
		if err := read(ctx, m, name, keys, out); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
		}
	}
	return out, errors.Join(errs...)
}

func (l *Linker) jellyCollection(ctx context.Context, m domain.MediaServer, name string, keys map[string]int64, out map[int64]bool) error {
	boxes, err := l.jellyList(ctx, m, "Recursive=true&IncludeItemTypes=BoxSet")
	if err != nil {
		return err
	}
	for _, b := range boxes {
		if b.ID == "" || !strings.EqualFold(strings.TrimSpace(b.Name), name) {
			continue
		}
		items, err := l.jellyList(ctx, m, "Recursive=true&IncludeItemTypes=Movie,Series&Fields=ProviderIds&ParentId="+url.QueryEscape(b.ID))
		if err != nil {
			return err
		}
		for _, it := range items {
			if title := jellyTitle(it, keys); title != 0 {
				out[title] = true
			}
		}
	}
	return nil
}

func (l *Linker) plexCollection(ctx context.Context, m domain.MediaServer, name string, keys map[string]int64, out map[int64]bool) error {
	secs, err := l.plexSections(ctx, m)
	if err != nil {
		return err
	}
	type entry struct {
		RatingKey string `xml:"ratingKey,attr"`
		Title     string `xml:"title,attr"`
		Type      string `xml:"type,attr"`
		GUID      string `xml:"guid,attr"`
		Guids     []struct {
			ID string `xml:"id,attr"`
		} `xml:"Guid"`
	}
	list := func(path string) ([]entry, error) {
		var all []entry
		for start := 0; ; start += watchPage {
			b, err := l.do(ctx, m, http.MethodGet, path+plexRange(start), nil)
			if err != nil {
				return nil, err
			}
			var mc struct {
				Videos      []entry `xml:"Video"`
				Directories []entry `xml:"Directory"`
			}
			if err := outbound.UnmarshalXML(b, &mc); err != nil {
				return nil, errors.New("the server's answer was not a Plex library list")
			}
			page := append(mc.Videos, mc.Directories...)
			all = append(all, page...)
			if len(page) < watchPage {
				return all, nil
			}
		}
	}
	for _, s := range secs {
		if s.Type != "movie" && s.Type != "show" {
			continue
		}
		boxes, err := list("/library/sections/" + url.PathEscape(s.Key) + "/collections?includeCollections=1")
		if err != nil {
			return err
		}
		for _, box := range boxes {
			if box.RatingKey == "" || !strings.EqualFold(strings.TrimSpace(box.Title), name) {
				continue
			}
			items, err := list("/library/collections/" + url.PathEscape(box.RatingKey) + "/children?includeGuids=1")
			if err != nil {
				return err
			}
			for _, it := range items {
				// A season or an episode in the collection never picks its show.
				if it.Type != "movie" && it.Type != "show" {
					continue
				}
				for _, g := range append([]string{it.GUID}, guidIDs(it.Guids)...) {
					if title := keys[it.Type+"|"+plexGUID(g)]; title != 0 {
						out[title] = true
						break
					}
				}
			}
		}
	}
	return nil
}

func (l *Linker) siloCollection(ctx context.Context, m domain.MediaServer, name string, keys map[string]int64, out map[int64]bool) error {
	// This list is not paged.
	b, err := l.do(ctx, m, http.MethodGet, "/api/v2/admin/collections", nil)
	if err != nil {
		return err
	}
	var list struct {
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"items"`
	}
	if json.Unmarshal(b, &list) != nil || list.Items == nil {
		return errors.New("the server's answer was not a collection list")
	}
	var boxes []string
	for _, c := range list.Items {
		if c.ID != "" && strings.EqualFold(strings.TrimSpace(c.Title), name) {
			boxes = append(boxes, c.ID)
		}
	}
	members := map[string]bool{}
	for _, box := range boxes {
		err := l.siloPaged(ctx, m, "/api/v2/admin/collections/"+url.PathEscape(box)+"/items", url.Values{}, func(raw json.RawMessage) error {
			var items []struct {
				MediaItemID string `json:"media_item_id"`
			}
			if err := json.Unmarshal(raw, &items); err != nil {
				return errors.New("the server's answer was not a collection's items")
			}
			for _, it := range items {
				members[it.MediaItemID] = true
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(members) == 0 {
		return nil
	}
	for kind, typ := range map[string]string{"movie": "movie", "show": "series"} {
		if err := l.siloWalk(ctx, m, "", typ, func(item string, ids []string) {
			if !members[item] {
				return
			}
			for _, id := range ids {
				if title := keys[kind+"|"+id]; title != 0 {
					out[title] = true
					return
				}
			}
		}); err != nil {
			return err
		}
	}
	return nil
}
