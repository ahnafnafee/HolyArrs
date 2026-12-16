package mediaservers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// The shared Plex library index: every job that needs a library's movies,
// shows or episodes reads them here. A kept list is brought up to date with
// what Plex changed since (updatedAt) and checked against Plex's own count,
// so a removed item is noticed; a count that differs, a Plex that gives no
// count and a list older than indexWhole are read whole.

var indexWhole = 24 * time.Hour

// Plex's library item types.
const (
	plexMovie       = "1"
	plexShow        = "2"
	plexEpisodeType = "4"
)

// libItem is one movie, show or episode in the index.
type libItem struct {
	key, show, updatedAt string
	thumb, art           string
	ids                  []string // tmdb:1, tvdb:2, imdb:tt3
}

// libList is one library's list of one type.
type libList struct {
	mu     sync.Mutex
	items  []libItem
	source string // the address and token it was read with
	whole  time.Time
	newest int64 // the highest updatedAt seen
}

// plexLibrary lists every item of typ in one Plex library.
func (l *Linker) plexLibrary(ctx context.Context, m domain.MediaServer, section, typ string) ([]libItem, error) {
	v, _ := l.index.LoadOrStore(strconv.FormatInt(m.ID, 10)+"|"+section+"|"+typ, &libList{})
	list := v.(*libList)
	list.mu.Lock()
	defer list.mu.Unlock()
	source := m.URL
	if m.TokenSecretID != nil {
		source += "|" + strconv.FormatInt(*m.TokenSecretID, 10)
	}
	path := "/library/sections/" + url.PathEscape(section) + "/all?type=" + typ
	if typ != plexEpisodeType {
		path += "&includeGuids=1"
	}
	if list.source == source && list.newest > 0 && time.Since(list.whole) < indexWhole {
		ok, err := l.updateList(ctx, m, list, path, section, typ)
		if err != nil {
			return nil, err
		}
		if ok {
			return slices.Clone(list.items), nil
		}
	}
	at := time.Now()
	items, newest, err := l.plexPages(ctx, m, path)
	if err != nil {
		return nil, err
	}
	list.items, list.newest, list.source, list.whole = items, newest, source, at
	return slices.Clone(items), nil
}

// updateList adds what changed to a kept list; false means read it whole.
func (l *Linker) updateList(ctx context.Context, m domain.MediaServer, list *libList, path, section, typ string) (bool, error) {
	changed, newest, err := l.plexPages(ctx, m, path+"&updatedAt%3E="+strconv.FormatInt(list.newest, 10))
	if err != nil {
		return false, err
	}
	b, err := l.do(ctx, m, http.MethodGet, "/library/sections/"+url.PathEscape(section)+"/all?type="+typ+"&X-Plex-Container-Start=0&X-Plex-Container-Size=0", nil)
	if err != nil {
		return false, err
	}
	var mc struct {
		Total *int `xml:"totalSize,attr"`
	}
	if outbound.UnmarshalXML(b, &mc) != nil || mc.Total == nil {
		return false, nil
	}
	at := make(map[string]int, len(list.items))
	for i, it := range list.items {
		at[it.key] = i
	}
	items := slices.Clone(list.items)
	for _, it := range changed {
		if i, ok := at[it.key]; ok {
			items[i] = it
		} else {
			at[it.key] = len(items)
			items = append(items, it)
		}
	}
	if len(items) != *mc.Total {
		return false, nil
	}
	list.items, list.newest = items, max(list.newest, newest)
	return true, nil
}

// plexPages reads one library list a page at a time, with the highest
// updatedAt in it.
func (l *Linker) plexPages(ctx context.Context, m domain.MediaServer, path string) ([]libItem, int64, error) {
	var out []libItem
	var newest int64
	for start := 0; ; start += watchPage {
		b, err := l.do(ctx, m, http.MethodGet, path+plexRange(start), nil)
		if err != nil {
			return nil, 0, err
		}
		type guid struct {
			ID string `xml:"id,attr"`
		}
		type entry struct {
			RatingKey string `xml:"ratingKey,attr"`
			Show      string `xml:"grandparentRatingKey,attr"`
			UpdatedAt string `xml:"updatedAt,attr"`
			Thumb     string `xml:"thumb,attr"`
			Art       string `xml:"art,attr"`
			GUID      string `xml:"guid,attr"`
			Guids     []guid `xml:"Guid"`
		}
		var mc struct {
			Videos      []entry `xml:"Video"`
			Directories []entry `xml:"Directory"`
		}
		if err := outbound.UnmarshalXML(b, &mc); err != nil {
			return nil, 0, errors.New("the server's answer was not a Plex library list")
		}
		page := append(mc.Videos, mc.Directories...)
		for _, d := range page {
			if d.RatingKey == "" {
				continue
			}
			it := libItem{key: d.RatingKey, show: d.Show, updatedAt: d.UpdatedAt, thumb: d.Thumb, art: d.Art}
			if id := plexGUID(d.GUID); id != "" {
				it.ids = append(it.ids, id)
			}
			for _, g := range d.Guids {
				if id := plexGUID(g.ID); id != "" {
					it.ids = append(it.ids, id)
				}
			}
			if n, err := strconv.ParseInt(d.UpdatedAt, 10, 64); err == nil {
				newest = max(newest, n)
			}
			out = append(out, it)
		}
		if len(page) < watchPage {
			return out, newest, nil
		}
	}
}

// gone says Plex no longer has an item the index listed.
func gone(err error) bool { return err != nil && doctor.Of(err) == doctor.NotFound }

// forgetIndex drops a server's kept lists: one was missing a removal (an
// item went and another came, so the count still matched), and the next
// read is whole.
func (l *Linker) forgetIndex(m domain.MediaServer) {
	prefix := strconv.FormatInt(m.ID, 10) + "|"
	l.index.Range(func(k, _ any) bool {
		if strings.HasPrefix(k.(string), prefix) {
			l.index.Delete(k)
		}
		return true
	})
}
