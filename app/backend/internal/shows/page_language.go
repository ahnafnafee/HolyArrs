package shows

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Library lists and History keep the English record (matching and file names
// use it) and show names in the language the page is shown in on the way out,
// as Explore does: kept texts for a title, TMDB season text for episodes.

// seasonAsks is how many seasons the whole app asks at once; seasonWait is how long a
// page waits for them. A season not back in time shows English this once and
// lands in the cache for the next view.
const seasonAsks = 6

var seasonWait = 3 * time.Second

// SeasonNames lets another module's list (Downloads) name episodes as these pages do.
var SeasonNames = seasonNames

// seasonNames is the page language's episode names of a trusted TMDB show,
// by TMDB season and episode number. A season TMDB cannot read keeps English.
func seasonNames(ctx context.Context, md metadata.Provider, tmdbID, lang string, seasons []int) map[[2]int]string {
	if md == nil || lang == "" || lang == "en" || tmdbID == "" || len(seasons) == 0 {
		return nil
	}
	st, ok := metadata.SeasonTexterFor(ctx, md)
	if !ok {
		return nil
	}
	// The asks outlive a slow page on purpose: what comes back late is cached.
	ask := context.WithoutCancel(ctx)
	var mu sync.Mutex
	out := map[[2]int]string{}
	done := make(chan struct{})
	var wg sync.WaitGroup
	for _, s := range seasons {
		wg.Add(1)
		go func(s int) {
			defer wg.Done()
			texts, err := askSeason(ask, st, tmdbID, s, lang)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for n, x := range texts {
				if x.Name != "" {
					out[[2]int{s, n}] = x.Name
				}
			}
		}(s)
	}
	go func() { wg.Wait(); close(done) }()
	timer := time.NewTimer(seasonWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	case <-ctx.Done():
	}
	mu.Lock()
	defer mu.Unlock()
	cp := make(map[[2]int]string, len(out))
	for k, v := range out {
		cp[k] = v
	}
	return cp
}

// seasonSlots caps season asks across every page at once; inflight joins a
// page to an ask for the same season already on its way.
var (
	seasonSlots = make(chan struct{}, seasonAsks)
	inflightMu  sync.Mutex
	inflight    = map[string]*seasonCall{}
)

type seasonCall struct {
	done  chan struct{}
	texts map[int]metadata.TitleText
	err   error
}

func askSeason(ctx context.Context, st metadata.SeasonTexter, tmdbID string, season int, lang string) (map[int]metadata.TitleText, error) {
	key := tmdbID + "/" + strconv.Itoa(season) + "/" + lang
	inflightMu.Lock()
	if c, ok := inflight[key]; ok {
		inflightMu.Unlock()
		<-c.done
		return c.texts, c.err
	}
	c := &seasonCall{done: make(chan struct{})}
	inflight[key] = c
	inflightMu.Unlock()
	seasonSlots <- struct{}{}
	c.texts, c.err = st.SeasonText(ctx, tmdbID, season, lang)
	<-seasonSlots
	inflightMu.Lock()
	delete(inflight, key)
	inflightMu.Unlock()
	close(c.done)
	return c.texts, c.err
}

// tmdbNumbers are an episode's own TMDB season and episode numbers: the
// chosen order's numbers differ only when TMDBSeason/TMDBEpisode say so.
func (v EpisodeView) tmdbNumbers() (int, int) {
	if v.TMDBSeason != nil && v.TMDBEpisode != nil {
		return *v.TMDBSeason, *v.TMDBEpisode
	}
	return v.Season, v.Episode
}

// localizeEpisodes puts listed episodes' names in the page language, on the
// views only; a show not on TMDB, or without text, keeps its names.
func localizeEpisodes(ctx context.Context, md metadata.Provider, r *http.Request, tmdbID string, vs []EpisodeView) {
	lang := metadata.TextLanguage(r)
	if lang == "en" || len(vs) == 0 {
		return
	}
	have := map[int]bool{}
	var seasons []int
	for _, v := range vs {
		if s, _ := v.tmdbNumbers(); !have[s] {
			have[s] = true
			seasons = append(seasons, s)
		}
	}
	sort.Ints(seasons)
	names := seasonNames(ctx, md, tmdbID, lang, seasons)
	for i := range vs {
		s, e := vs[i].tmdbNumbers()
		if n := names[[2]int{s, e}]; n != "" {
			vs[i].Name = n
		}
	}
}

// trusted is a title whose names may be shown from TMDB texts.
func (t pageTitle) trusted() bool {
	return t.tmdb != "" && t.source == "tmdb" && (t.kind == "movie" || t.kind == "show")
}

// localizeTitles puts History's title and episode names in the page language:
// title names from the texts kept with each title's details (no outside
// call), episode names from TMDB season text (cached; capped by seasonWait).
func (p *EventPage) localizeTitles(ctx context.Context, md metadata.Provider, lang string) {
	if lang == "" || lang == "en" || md == nil {
		return
	}
	if x, ok := metadata.TexterFor(ctx, md); ok {
		for id, t := range p.titles {
			if !t.trusted() || t.custom {
				continue
			}
			if k, kept := x.KeptText(ctx, t.kind, t.tmdb, lang); kept && k.Name != "" {
				if k.Name != t.name {
					t.original, t.name = t.name, k.Name
				}
				p.titles[id] = t
			}
		}
	}
	// Episode lines: stored season/episode numbers are TMDB's own.
	seasons := map[int64]map[int]bool{}
	note := func(title int64, season int) {
		if t, ok := p.titles[title]; !ok || !t.trusted() || t.kind != "show" {
			return
		}
		if seasons[title] == nil {
			seasons[title] = map[int]bool{}
		}
		seasons[title][season] = true
	}
	for _, s := range p.slots {
		if !s.isTrack {
			note(s.title, s.line.Season)
		}
	}
	for _, it := range p.itemTitles() {
		note(it.title, it.season)
	}
	if len(seasons) == 0 {
		return
	}
	names := map[int64]map[[2]int]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for title, set := range seasons {
		list := make([]int, 0, len(set))
		for s := range set {
			list = append(list, s)
		}
		sort.Ints(list)
		wg.Add(1)
		go func(title int64, list []int) {
			defer wg.Done()
			n := seasonNames(ctx, md, p.titles[title].tmdb, lang, list)
			mu.Lock()
			names[title] = n
			mu.Unlock()
		}(title, list)
	}
	wg.Wait()
	for id, s := range p.slots {
		if n := names[s.title][[2]int{s.line.Season, s.line.Episode}]; n != "" && !s.isTrack {
			s.line.Name = n
			p.slots[id] = s
		}
	}
	for id, l := range p.items {
		if n := names[p.itemTitle[id]][[2]int{l.Season, l.Episode}]; n != "" {
			l.Name = n
			p.items[id] = l
		}
	}
}

type itemRef struct {
	title  int64
	season int
}

// itemTitles are the page's delete-Event items with their title.
func (p *EventPage) itemTitles() []itemRef {
	out := make([]itemRef, 0, len(p.items))
	for id, l := range p.items {
		out = append(out, itemRef{title: p.itemTitle[id], season: l.Season})
	}
	return out
}
