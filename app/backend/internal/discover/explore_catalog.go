package discover

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

const (
	// catalogWant is how many titles one answer tries to hold before it stops
	// reading further TMDB pages; catalogReads caps the lists read for that, so
	// several kinds and languages never multiply into a burst.
	catalogWant  = 18
	catalogReads = 12
	// catalogMaxPage is the last page TMDB serves.
	catalogMaxPage = 500
	// catalogMaxPick caps the genres and languages of one filter.
	catalogMaxPick = 10
	catalogMaxLang = 5
)

// Vote floors keep a title with a handful of votes off the top of a list
// sorted or filtered by score.
const (
	catalogTopVotes    = 200
	catalogScoredVotes = 50
	catalogNewVotes    = 5
)

// catalogFilter is one filtered catalog ask.
type catalogFilter struct {
	sw, sort       string
	with, without  []string // genre names of the tab's first kind
	from, to       string
	min, max       float64
	// minVotes is the fewest TMDB votes a title may have (0 for any); rated drops titles nobody has scored.
	minVotes int
	rated    bool
	langs, noLangs []string
	// origin is the country a title comes from, empty for any.
	origin string
	// services are TMDB watch provider ids joined by |, in region.
	services, region string
}

// exploreCatalog answers GET /api/v1/explore/catalog?type=&sort=popular|score|newest
// &with=&without=<genre ids>&from=&to=<date>&min=&max=<score>&lang=&nolang=<codes>
// &origin=<country>&page=:
// the Explore grid. Lists are comma-joined; next is the page to ask for after
// this one, 0 at the end.
func (h *Handlers) exploreCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, page, err := parseCatalog(q)
	if err != nil {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	view := h.KidMax(r)
	var kinds []string
	for _, k := range engine.Kinds(f.sw) {
		if len(h.KindsOn(k)) > 0 && !view.Hides(k) {
			kinds = append(kinds, k)
		}
	}
	if !h.Cache.Allow(h.UserID(r), time.Now()) {
		w.Header().Set("Retry-After", "60")
		webserver.Fail(w, http.StatusTooManyRequests, "too many Explore requests; try again in a minute")
		return
	}
	ctx := r.Context()
	lister, ok := metadata.ExploreListerFor(ctx, h.Metadata)
	pager, paged := lister.(metadata.PagedLister)
	items := []metadata.DiscoverItem{}
	next := 0
	if ok && paged && len(kinds) > 0 {
		items, next, err = catalogRead(ctx, pager, lister, f, kinds, page, time.Now())
		if err != nil {
			if DetailsBusy(err) || errors.Is(err, context.Canceled) {
				w.Header().Set("Retry-After", "5")
				webserver.Fail(w, http.StatusServiceUnavailable, "The metadata server is slow right now. This comes back on its own.")
				return
			}
			webserver.Internal(w, "api", err)
			return
		}
	}
	if view.Max != "" {
		allowed := map[string]bool{}
		for _, it := range h.KidItems(ctx, view, items, 0) {
			allowed[it.Kind+":"+it.TMDBID] = true
		}
		items = slices.DeleteFunc(items, func(it metadata.DiscoverItem) bool { return !allowed[it.Kind+":"+it.TMDBID] })
	}
	views, err := h.JoinItems(ctx, items, h.UserID(r), len(items))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	FillText(r, h.Metadata, views)
	h.Caching(w, r, "private, no-cache")
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"items": views, "next": next})
}

// catalogRead reads TMDB pages from page on until it holds enough titles that
// pass the filters TMDB cannot apply itself (score ceiling, excluded
// languages).
func catalogRead(ctx context.Context, pager metadata.PagedLister, lister metadata.ExploreLister, f catalogFilter, kinds []string, page int, now time.Time) ([]metadata.DiscoverItem, int, error) {
	type source struct {
		kind, path string
		q          url.Values
		pages      int
	}
	var sources []*source
	// TMDB takes one original language a list, so each picked one is its own.
	langs := f.langs
	if len(langs) == 0 {
		langs = []string{""}
	}
	for _, kind := range kinds {
		q, ok, err := catalogQuery(ctx, lister, f, kind, now)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			continue
		}
		path := "/discover/movie"
		if kind == "show" {
			path = "/discover/tv"
		}
		for _, l := range langs {
			v := url.Values{}
			for k, x := range q {
				v[k] = x
			}
			if l != "" {
				v.Set("with_original_language", l)
			}
			sources = append(sources, &source{kind: kind, path: path, q: v, pages: page})
		}
	}
	out := []metadata.DiscoverItem{}
	seen := map[string]bool{}
	// The first page of every list is always read; more only within the cap.
	for reads := 0; (reads == 0 || reads+len(sources) <= catalogReads) && len(out) < catalogWant && page <= catalogMaxPage; page++ {
		var batch []metadata.DiscoverItem
		more := false
		for _, s := range sources {
			if page > s.pages {
				continue
			}
			s.q.Set("page", strconv.Itoa(page))
			reads++
			got, pages, err := pager.ExplorePage(ctx, s.kind, s.path, s.q)
			if err != nil {
				// Keep what was read; the next ask starts at this page.
				if len(out) > 0 {
					return out, page, nil
				}
				return nil, 0, err
			}
			s.pages = pages
			more = more || pages > page
			for _, it := range got {
				key := it.Kind + ":" + it.TMDBID
				if seen[key] || slices.Contains(f.noLangs, it.Lang) || (f.max < 10 && it.VoteAverage > f.max) {
					continue
				}
				seen[key] = true
				batch = append(batch, it)
			}
		}
		catalogSort(batch, f.sort)
		out = append(out, batch...)
		if !more {
			return out, 0, nil
		}
	}
	if page > catalogMaxPage {
		page = 0
	}
	return out, page, nil
}

// catalogSort orders one page's titles from several lists as TMDB orders each.
func catalogSort(items []metadata.DiscoverItem, by string) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch by {
		case "score":
			return a.VoteAverage > b.VoteAverage
		case "newest":
			return a.Released > b.Released
		}
		return a.Popularity > b.Popularity
	})
}

// catalogQuery is the TMDB discover query of one kind; ok is false when the
// picked genres leave that kind nothing to show.
func catalogQuery(ctx context.Context, lister metadata.ExploreLister, f catalogFilter, kind string, now time.Time) (url.Values, bool, error) {
	v := url.Values{"include_adult": {"false"}}
	ids := func(names []string) ([]string, int, error) {
		var out []string
		missing := 0
		for _, name := range names {
			// Under All the names are movie genres; TV merges some of them.
			if f.sw == "all" && kind == "show" && engine.ShowGenreFor(name) != "" {
				name = engine.ShowGenreFor(name)
			}
			id, err := lister.GenreID(ctx, kind, name)
			if err != nil {
				return nil, 0, err
			}
			if id == 0 {
				missing++
			} else if s := strconv.FormatInt(id, 10); !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out, missing, nil
	}
	with, missing, err := ids(f.with)
	if err != nil || missing > 0 {
		return nil, false, err
	}
	without, _, err := ids(f.without)
	if err != nil {
		return nil, false, err
	}
	if len(with) > 0 {
		v.Set("with_genres", strings.Join(with, ","))
	}
	if len(without) > 0 {
		v.Set("without_genres", strings.Join(without, ","))
	}
	date := "primary_release_date"
	if kind == "show" {
		date = "first_air_date"
	}
	to, votes := f.to, 0
	if f.min > 0 || f.max < 10 {
		votes = catalogScoredVotes
	}
	switch f.sort {
	case "score":
		v.Set("sort_by", "vote_average.desc")
		votes = catalogTopVotes
	case "newest":
		v.Set("sort_by", date+".desc")
		votes = max(votes, catalogNewVotes)
		if to == "" {
			to = now.UTC().Format(time.DateOnly)
		}
	default:
		v.Set("sort_by", "popularity.desc")
	}
	votes = max(votes, f.minVotes)
	if f.rated {
		votes = max(votes, 1)
	}
	if votes > 0 {
		v.Set("vote_count.gte", strconv.Itoa(votes))
	}
	if f.min > 0 {
		v.Set("vote_average.gte", strconv.FormatFloat(f.min, 'f', -1, 64))
	}
	if f.origin != "" {
		v.Set("with_origin_country", f.origin)
	}
	if f.services != "" {
		v.Set("with_watch_providers", f.services)
		v.Set("watch_region", f.region)
		v.Set("with_watch_monetization_types", "flatrate")
	}
	if f.from != "" {
		v.Set(date+".gte", f.from)
	}
	if to != "" {
		v.Set(date+".lte", to)
	}
	return v, true, nil
}

func parseCatalog(q url.Values) (catalogFilter, int, error) {
	f := catalogFilter{sort: q.Get("sort"), from: q.Get("from"), to: q.Get("to"), max: 10}
	var ok bool
	if f.sw, ok = ExploreSwitch(q.Get("type")); !ok {
		return f, 0, errors.New("type must be all, movies or shows")
	}
	if f.sort == "" {
		f.sort = "popular"
	}
	if f.sort != "popular" && f.sort != "score" && f.sort != "newest" {
		return f, 0, errors.New("sort must be popular, score or newest")
	}
	for _, d := range []string{f.from, f.to} {
		if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
			return f, 0, errors.New("from and to must be dates (YYYY-MM-DD)")
		}
	}
	for _, s := range []struct {
		name string
		into *float64
	}{{"min", &f.min}, {"max", &f.max}} {
		if t := q.Get(s.name); t != "" {
			n, err := strconv.ParseFloat(t, 64)
			if err != nil || n < 0 || n > 10 || n*2 != math.Trunc(n*2) {
				return f, 0, errors.New("min and max must be a score from 0 to 10, in steps of 0.5")
			}
			*s.into = n
		}
	}
	if t := q.Get("votes"); t != "" {
		n, err := strconv.Atoi(t)
		if err != nil || n < 0 || n > 100000 {
			return f, 0, errors.New("votes must be a number from 0 to 100000")
		}
		f.minVotes = n
	}
	f.rated = q.Get("rated") == "1"
	list := func(name string) []string {
		if q.Get(name) == "" {
			return nil
		}
		return strings.Split(q.Get(name), ",")
	}
	kind := engine.Kinds(f.sw)[0]
	for _, s := range []struct {
		name string
		into *[]string
	}{{"with", &f.with}, {"without", &f.without}} {
		for _, t := range list(s.name) {
			_, genre, ok := ExploreGenreParam(t, kind)
			if !ok || genre == "" || len(*s.into) >= catalogMaxPick {
				return f, 0, errors.New("with and without must be TMDB genre ids of that type")
			}
			*s.into = append(*s.into, genre)
		}
	}
	f.langs, f.noLangs = list("lang"), list("nolang")
	code := func(l string) bool { return len(l) == 2 && l[0] >= 'a' && l[0] <= 'z' && l[1] >= 'a' && l[1] <= 'z' }
	if len(f.langs) > catalogMaxLang || len(f.noLangs) > catalogMaxPick || !all(f.langs, code) || !all(f.noLangs, code) {
		return f, 0, errors.New("lang and nolang must be two-letter language codes")
	}
	f.origin = strings.ToUpper(q.Get("origin"))
	if f.origin != "" && !IsCountry(f.origin) {
		return f, 0, errors.New("origin must be a two-letter country code")
	}
	f.services, f.region = q.Get("services"), strings.ToUpper(q.Get("region"))
	if (f.services != "" || f.region != "") && (!metadata.ServiceIDs(f.services) || !IsCountry(f.region)) {
		return f, 0, errors.New("services needs ids joined by | and region a country code")
	}
	page := 1
	if t := q.Get("page"); t != "" {
		n, err := strconv.Atoi(t)
		if err != nil || n < 1 || n > catalogMaxPage {
			return f, 0, errors.New("page must be 1 to 500")
		}
		page = n
	}
	return f, page, nil
}

func all(s []string, ok func(string) bool) bool {
	return !slices.ContainsFunc(s, func(v string) bool { return !ok(v) })
}
