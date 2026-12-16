package downloads

import (
	"net/http"
	"slices"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// localEpisodes puts the listed episodes' names in the page language, as
// History and the calendar do (#2220); a show without text keeps its names.
func (a *Web) localEpisodes(r *http.Request, q database.Lister, slots map[int64]slotInfo) {
	lang := metadata.TextLanguage(r)
	if lang == "en" || a.Metadata == nil || a.SeasonNames == nil {
		return
	}
	seasons := map[int64][]int{}
	var ids []int64
	for _, si := range slots {
		if !si.full || si.kind != "show" {
			continue
		}
		if seasons[si.titleID] == nil {
			ids = append(ids, si.titleID)
		}
		if !slices.Contains(seasons[si.titleID], si.line.Season) {
			seasons[si.titleID] = append(seasons[si.titleID], si.line.Season)
		}
	}
	if len(ids) == 0 {
		return
	}
	names := map[int64]map[[2]int]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for id, tmdb := range mediafiles.ShowTMDBIDs(r.Context(), q, ids) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := a.SeasonNames(r.Context(), a.Metadata, tmdb, lang, seasons[id])
			mu.Lock()
			defer mu.Unlock()
			names[id] = n
		}()
	}
	wg.Wait()
	for slot, si := range slots {
		if n := names[si.titleID][[2]int{si.line.Season, si.line.Episode}]; n != "" {
			si.line.Name = n
			slots[slot] = si
		}
	}
}
