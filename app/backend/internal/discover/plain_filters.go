package discover

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// Search's filters (#1222): years, a lowest score and kinds of titles left
// out. The words fill them ("80s horror rated 7+ no anime") and the Filters
// sheet sets them as year_from, year_to, min_rating, without and kind; a
// value the sheet sends wins over the words. Titles outside the Library come
// from TMDB discover with the same filters, cached like Browse.

// leftOutKinds are the kinds that are not one TMDB genre: anime is
// animation first made in Japanese, kids is Family or Kids.
var leftOutKinds = map[string]bool{"anime": true, "kids": true}

// genreName is the TMDB genre name (movie or show list) for a sheet value
// in any case, "anime" or "kids" for those kinds, or "".
func genreName(v string) string {
	v = strings.TrimSpace(v)
	if leftOutKinds[strings.ToLower(v)] {
		return strings.ToLower(v)
	}
	for _, kind := range []string{"movie", "show"} {
		for _, name := range engine.Genres[kind] {
			if strings.EqualFold(name, v) {
				return name
			}
		}
	}
	return ""
}

// sheetGenres reads a comma list of genres, dropping unknown and repeated ones.
func sheetGenres(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if g := genreName(x); g != "" && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// ratedVotes is the fewest votes a title needs to count for a lowest score,
// so a title with a handful of perfect votes does not top the list.
const ratedVotes = 50

// WithFilters lays the sheet's filters in v over q. Values out of range are
// ignored.
func WithFilters(q PlainQuery, v url.Values) PlainQuery {
	set := false
	if n, err := strconv.Atoi(v.Get("year_from")); err == nil && n >= minYear && n <= maxYear {
		q.YearFrom, set = n, true
	}
	if n, err := strconv.Atoi(v.Get("year_to")); err == nil && n >= minYear && n <= maxYear {
		q.YearTo, set = n, true
	}
	if q.YearFrom != 0 && q.YearTo != 0 && q.YearFrom > q.YearTo {
		q.YearFrom, q.YearTo = q.YearTo, q.YearFrom
	}
	if n, err := strconv.ParseFloat(v.Get("min_rating"), 64); err == nil && n >= 1 && n <= 10 {
		q.MinRating, set = n, true
	}
	if n, err := strconv.ParseFloat(v.Get("max_rating"), 64); err == nil && n >= 1 && n < 10 {
		q.MaxRating, set = n, true
	}
	if q.MinRating > 0 && q.MaxRating > 0 && q.MinRating > q.MaxRating {
		q.MinRating, q.MaxRating = q.MaxRating, q.MinRating
	}
	if gs := sheetGenres(v.Get("genres")); len(gs) > 0 {
		// The sheet's genres replace the words' ("kids" asked for is Family).
		q.Genres, set = nil, true
		for _, g := range gs {
			if g == "kids" {
				g = "Family"
			}
			q.Genres = append(q.Genres, g)
		}
	}
	for _, g := range sheetGenres(v.Get("without")) {
		if !slices.Contains(q.Genres, g) {
			q.addWithout(strings.ToLower(g))
			set = true
		}
	}
	if k := v.Get("kind"); k == "movie" || k == "show" {
		q.Kind, set = k, true
	}
	if set && q.Plain {
		// A plain name with filters: the name stays, the filters apply.
		q.Plain = false
	}
	return q
}

// Filtered reports whether q holds a filter that needs no name.
func (q PlainQuery) Filtered() bool {
	return q.YearFrom != 0 || q.YearTo != 0 || q.MinRating > 0 || q.MaxRating > 0 || len(q.Without) > 0 || len(q.Genres) > 0
}

// scoreFits: score is within min and max (0: no limit on that side).
func scoreFits(min, max, score float64) bool {
	return (min <= 0 || score >= min) && (max <= 0 || score <= max)
}

// libraryScore is a Library title's score out of 10: IMDb's when known,
// else the metadata score; 0 when neither is.
func libraryScore(t mediafiles.Title) float64 {
	if t.IMDbRating != nil && *t.IMDbRating > 0 {
		return *t.IMDbRating
	}
	if t.Score != nil {
		return *t.Score
	}
	return 0
}

// leftOutBy reports whether a title with these genres and original language
// is left out by without. Anime is animation first made in Japanese.
func leftOutBy(without, genres []string, lang string) bool {
	has := func(g string) bool {
		for _, x := range genres {
			if strings.EqualFold(x, g) {
				return true
			}
		}
		return false
	}
	for _, w := range without {
		switch w {
		case "animation":
			if has("Animation") {
				return true
			}
		case "anime":
			if has("Animation") && lang == "ja" {
				return true
			}
		case "kids":
			if has("Family") || has("Kids") {
				return true
			}
		default:
			// Any other genre: by name, or the show genre that holds it.
			if has(w) || (showGenres[genreName(w)] != "" && has(showGenres[genreName(w)])) {
				return true
			}
		}
	}
	return false
}

// genreIDs are the TMDB ids of a genre name (or anime, kids) for a kind.
func genreIDs(g, kind string) []string {
	switch strings.ToLower(g) {
	case "anime":
		return []string{"16"}
	case "kids":
		if kind == "show" {
			return []string{"10751", "10762"}
		}
		return []string{"10751"}
	}
	g = genreName(g)
	if kind == "show" && showGenres[g] != "" {
		g = showGenres[g]
	}
	var ids []string
	for id, name := range engine.Genres[kind] {
		if name == g {
			ids = append(ids, strconv.Itoa(id))
		}
	}
	return ids
}

// discoverRequest is the TMDB discover list for q and one kind; false when
// the kind has none of the wanted genres (Reality for movies).
func discoverRequest(q PlainQuery, kind string) (engine.Request, bool) {
	r := engine.Request{List: "discover", Kind: kind, MinVotes: 20}
	var ids []string
	for _, g := range q.Genres {
		for _, id := range genreIDs(g, kind) {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	if len(q.Genres) > 0 && len(ids) == 0 {
		return r, false
	}
	slices.Sort(ids)
	r.Genres = strings.Join(ids, "|")
	if len(q.Genres) == 1 && strings.EqualFold(q.Genres[0], "anime") {
		r.Lang = "ja"
	}
	var out []string
	for _, w := range q.Without {
		if w == "anime" {
			continue // Japanese animation only: left out after the list comes back
		}
		for _, id := range genreIDs(w, kind) {
			if !slices.Contains(out, id) && !slices.Contains(ids, id) {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	r.Without = strings.Join(out, ",")
	if q.YearFrom != 0 {
		r.From = fmt.Sprintf("%04d-01-01", q.YearFrom)
	}
	if q.YearTo != 0 {
		r.To = fmt.Sprintf("%04d-12-31", q.YearTo)
	}
	if q.MinRating > 0 {
		r.MinVote, r.MinVotes = q.MinRating, ratedVotes
	}
	if q.MaxRating > 0 {
		// The metadata server takes no highest score: titles over it are
		// dropped after the list comes back.
		r.MinVotes = ratedVotes
	}
	return r, true
}

// seriesTries is how many search rows are looked up for their film series.
const seriesTries = 3

// seriesOf lists the movies of the film series of the first movie named
// name that belongs to one, oldest first; none when it has no series.
func (h *Handlers) seriesOf(ctx context.Context, r *http.Request, name string) ([]metadata.DiscoverItem, error) {
	ms, err := h.Metadata.Search(metadata.SearchContext(ctx, r), name, 0)
	if err != nil {
		return nil, err
	}
	ms = h.KidMovies(ctx, h.KidMax(r), ms)
	lister, _ := metadata.ExploreListerFor(ctx, h.Metadata)
	cl, ok := lister.(metadata.CollectionLister)
	if !ok {
		return nil, nil
	}
	for i, m := range ms {
		if i == seriesTries {
			break
		}
		id := m.IDs["tmdb"]
		if id == "" {
			continue
		}
		col := m.Collection
		if col == nil && !m.CollectionKnown {
			full, err := h.Metadata.Movie(ctx, "tmdb:"+id)
			if err != nil {
				return nil, err
			}
			col = full.Collection
		}
		if col == nil || col.ID == "" {
			continue
		}
		parts, err := cl.CollectionParts(ctx, col.ID)
		if err != nil {
			return nil, err
		}
		return h.KidItems(ctx, h.KidMax(r), parts, 0), nil
	}
	return nil, nil
}
