package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// itemRefresh is the query of a Jellyfin item refresh: look through its
// folders again and fill only missing details, so titles and episode numbers
// already there stay (a replace-all refresh can wipe them).
const itemRefresh = "/Refresh?Recursive=true&MetadataRefreshMode=Default&ImageRefreshMode=Default&ReplaceAllMetadata=false&ReplaceAllImages=false"

// jellyfinRefresh refreshes, for each folder of the batch, the show or the
// album at that folder, else the library that holds it (a movie, a new show or
// album, a delete). Jellyfin 12.2 does not find a replaced movie file from the
// movie's own refresh, or a new album or track from the artist's, so those
// never get a title refresh. A folder in two libraries is refreshed in both. A folder
// in no library, a server that does not list its libraries or their titles,
// or a refresh it refuses, gets one full library refresh, as before.
func (l *Linker) jellyfinRefresh(ctx context.Context, m domain.MediaServer, us []Update) error {
	libs, err := l.jellyfinLibraries(ctx, m)
	if err != nil {
		return l.jellyfinRefreshAll(ctx, m)
	}
	listed := map[string][]jellyfinItem{}
	var ids []string
	seen := map[string]bool{}
	inLib := map[string]string{} // show id -> its library key
	add := func(id, lib string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		if id != lib {
			inLib[id] = lib
		}
	}
	for _, u := range us {
		u.Path = strings.TrimRight(u.Path, `/\`)
		holding := holdingLibraries(libs, u.Path)
		if len(holding) == 0 && u.Flat {
			// A flat Library folder's root is the library's own folder: that
			// library is the one that changed, not every library.
			holding = ownLibraries(libs, u.Path)
		}
		if len(holding) == 0 {
			return l.jellyfinRefreshAll(ctx, m)
		}
		for _, lib := range holding {
			if u.Change == Deleted || u.Left || (lib.Kind != "show" && lib.Kind != "music") {
				add(lib.Key, lib.Key)
				continue
			}
			list := func(parent string) ([]jellyfinItem, error) {
				items, ok := listed[parent]
				if !ok {
					items, err = l.jellyfinItems(ctx, m, parent)
					if err != nil {
						return nil, err
					}
					listed[parent] = items
				}
				return items, nil
			}
			items, err := list(lib.Key)
			if err != nil {
				return l.jellyfinRefreshAll(ctx, m)
			}
			found := false
			for _, it := range items {
				if it.ID == "" || it.Path == "" {
					continue
				}
				if lib.Kind == "show" {
					// The show's folder itself, a folder inside it (a season),
					// or a show below the changed folder.
					if it.Path == u.Path || under(u.Path, it.Path) || under(it.Path, u.Path) {
						add(it.ID, lib.Key)
						found = true
					}
					continue
				}
				// Music: an album folder Jellyfin already has, inside its
				// artist. The artist's own refresh misses new albums and
				// tracks; the album's finds new tracks at once.
				if !under(u.Path, it.Path) {
					continue
				}
				albums, err := list(it.ID)
				if err != nil {
					return l.jellyfinRefreshAll(ctx, m)
				}
				for _, al := range albums {
					if al.ID != "" && al.Path != "" && (al.Path == u.Path || under(u.Path, al.Path)) {
						add(al.ID, lib.Key)
						found = true
					}
				}
			}
			if !found {
				add(lib.Key, lib.Key)
			}
		}
	}
	failed := false
	for _, id := range ids {
		if lib, ok := inLib[id]; ok && seen[lib] {
			continue // its whole library is refreshed anyway
		}
		// One refused refresh (a show removed meanwhile) must not leave the
		// rest unrefreshed: go on, then make up for it with a full refresh.
		if _, err := l.do(ctx, m, http.MethodPost, "/Items/"+url.PathEscape(id)+itemRefresh, nil); err != nil {
			failed = true
		}
	}
	if failed {
		return l.jellyfinRefreshAll(ctx, m)
	}
	return nil
}

// jellyfinLibraries lists every Jellyfin library with its folders, of any
// type: a mixed or home-video library sharing a folder with a TV library must
// hear of the change too. Only TV libraries get the per-show refresh.
func (l *Linker) jellyfinLibraries(ctx context.Context, m domain.MediaServer) ([]Library, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/Library/VirtualFolders", nil)
	if err != nil {
		return nil, err
	}
	var vf []struct {
		CollectionType string   `json:"CollectionType"`
		Locations      []string `json:"Locations"`
		ItemID         string   `json:"ItemId"`
	}
	if err := json.Unmarshal(b, &vf); err != nil {
		return nil, err
	}
	var out []Library
	for _, f := range vf {
		if f.ItemID == "" {
			return nil, errors.New("a library has no id") // cannot be refreshed alone
		}
		kind := "other"
		switch strings.ToLower(f.CollectionType) {
		case "tvshows":
			kind = "show"
		case "music":
			kind = "music"
		}
		out = append(out, Library{Key: f.ItemID, Kind: kind, Paths: f.Locations})
	}
	return out, nil
}

func (l *Linker) jellyfinRefreshAll(ctx context.Context, m domain.MediaServer) error {
	_, err := l.do(ctx, m, http.MethodPost, "/Library/Refresh", nil)
	return err
}

// jellyfinItem is one title right under a library.
type jellyfinItem struct {
	ID   string `json:"Id"`
	Path string `json:"Path"`
}

// maxItemBytes bounds one library's title list. The list is read as it
// arrives, keeping only ids and paths, so a library of tens of thousands of
// shows fits; past it the batch gets the full refresh.
const maxItemBytes = 64 << 20

// jellyfinItems lists the titles right under a library with their paths.
func (l *Linker) jellyfinItems(ctx context.Context, m domain.MediaServer, lib string) ([]jellyfinItem, error) {
	var out []jellyfinItem
	notList := errors.New("the server's answer was not a title list")
	err := l.doStream(ctx, m, http.MethodGet, "/Items?ParentId="+url.QueryEscape(lib)+"&Fields=Path&EnableImages=false&EnableUserData=false&EnableTotalRecordCount=false", nil, maxItemBytes, func(r io.Reader) error {
		dec := json.NewDecoder(r)
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return notList
		}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			if k != "Items" {
				var skip json.RawMessage
				if err := dec.Decode(&skip); err != nil {
					return err
				}
				continue
			}
			if t, err := dec.Token(); err != nil || t != json.Delim('[') {
				return notList
			}
			for dec.More() {
				var it jellyfinItem
				if err := dec.Decode(&it); err != nil {
					return err
				}
				out = append(out, it)
			}
			if _, err := dec.Token(); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// holdingLibraries finds every library with a folder that holds p, as two
// libraries may share a folder. A library's own folder is not held: that is
// the whole library anyway.
func holdingLibraries(libs []Library, p string) []Library {
	var out []Library
	for _, lib := range libs {
		for _, root := range lib.Paths {
			if under(p, root) {
				out = append(out, lib)
				break
			}
		}
	}
	return out
}

// ownLibraries finds every library that has p itself as a folder.
func ownLibraries(libs []Library, p string) []Library {
	var out []Library
	for _, lib := range libs {
		for _, root := range lib.Paths {
			if root = strings.TrimRight(root, `/\`); root != "" && root == p {
				out = append(out, lib)
				break
			}
		}
	}
	return out
}

// under says whether p is inside the folder dir, with either separator.
func under(p, dir string) bool {
	dir = strings.TrimRight(dir, `/\`)
	return dir != "" && (strings.HasPrefix(p, dir+"/") || strings.HasPrefix(p, dir+`\`))
}
