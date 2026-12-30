package mediafiles

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// musicArtPrefix is the music picture route (music module).
const musicArtPrefix = "/api/v1/music-trending/art/"

// AlbumName is a matched album handed to the music picture warmer.
type AlbumName struct{ MBID, Name, Artist string }

// librarySearchMax bounds each list of a Library search: Search shows one row.
const librarySearchMax = 24

// LibraryAlbum is an album of a Library artist that a search matched.
type LibraryAlbum struct {
	ID      int64  `json:"id"`
	TitleID int64  `json:"title_id"`
	Name    string `json:"name"`
	Artist  string `json:"artist"`
	Year    int    `json:"year,omitempty"`
	// Image is the album's cover through the music picture route.
	Image string `json:"image,omitempty"`
}

// LibraryPerson is a person credited in Library titles that a search matched.
type LibraryPerson struct {
	Name   string            `json:"name"`
	Titles []LibraryPersonIn `json:"titles"`
}

// LibraryPersonIn is one Library title a person is credited in.
type LibraryPersonIn struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// librarySearch is Search's "In your Library" row: ?q=&kind=all|movie|show|music|people.
// It reads only the local database: titles by name, original name, aliases and
// year (accents and case folded), albums of Library artists and people
// credited in Library titles. Kid limits and parts that are off hide titles.
func (h *Handlers) librarySearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	term := strings.TrimSpace(q.Get("q"))
	kind := q.Get("kind")
	if kind == "" {
		kind = "all"
	}
	if !slices.Contains([]string{"all", "movie", "show", "music", "people"}, kind) {
		webserver.Fail(w, http.StatusBadRequest, "kind is all, movie, show, music or people")
		return
	}
	out := map[string]any{"titles": []any{}, "albums": []LibraryAlbum{}, "people": []LibraryPerson{}}
	webserver.CacheHeaders(w, "", false)
	if term == "" {
		webserver.WriteJSON(w, http.StatusOK, out)
		return
	}
	visible := func(t Title) bool {
		if h.KindShown != nil && !h.KindShown(t.Kind) {
			return false
		}
		return t.State != "removed" && h.TitleAllowed(r, t)
	}
	ctx := r.Context()
	if kind != "people" {
		want := map[string]string{"movie": "movie", "show": "show", "music": "artist"}[kind]
		ts, err := SearchTitlesOfKind(ctx, h.Store, term, want)
		if errors.Is(err, ErrTitleSearchQuery) {
			webserver.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		picked := make([]Title, 0, min(len(ts), librarySearchMax))
		for _, t := range ts {
			if len(picked) == librarySearchMax {
				break
			}
			if !visible(t) {
				continue
			}
			picked = append(picked, t)
		}
		if len(picked) > 0 && h.TitleBatch != nil {
			if ctx, err = h.TitleBatch(ctx, picked); err != nil {
				webserver.Internal(w, "api", err)
				return
			}
		}
		views := make([]any, 0, len(picked))
		for _, t := range picked {
			v, err := h.TitleView(ctx, t)
			if err != nil {
				webserver.Internal(w, "api", err)
				return
			}
			views = append(views, v)
		}
		if len(picked) > 0 && h.FillTitleViews != nil {
			h.FillTitleViews(r, picked, views)
		}
		out["titles"] = views
	}
	words := FoldWords(term)
	if len(words) == 0 {
		webserver.WriteJSON(w, http.StatusOK, out)
		return
	}
	if kind == "all" || kind == "music" {
		albums, err := h.libraryAlbums(r, words, visible)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		out["albums"] = albums
	}
	if kind == "all" || kind == "people" {
		people, err := h.LibraryPeople(r, words, visible)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		out["people"] = people
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) libraryAlbums(r *http.Request, words []string, visible func(Title) bool) ([]LibraryAlbum, error) {
	pre, args := FoldPrefilter("name", words)
	ps, err := database.Select[Part](r.Context(), h.Store.Read(), "parts", "kind = 'album' AND dropped_at IS NULL"+pre+" ORDER BY name, id", args...)
	if err != nil {
		return nil, err
	}
	artists := map[int64]*Title{}
	out := []LibraryAlbum{}
	var names []AlbumName
	var pending []Part
	var needIDs []int64
	queued := map[int64]bool{}

	flush := func() error {
		if len(needIDs) > 0 {
			ts, err := titlesByID(r.Context(), h.Store.Read(), needIDs)
			if err != nil {
				return err
			}
			for _, id := range needIDs {
				artists[id] = nil
			}
			for i := range ts {
				if visible(ts[i]) {
					t := ts[i]
					artists[t.ID] = &t
				}
			}
			needIDs = needIDs[:0]
		}
		for _, p := range pending {
			if len(out) == librarySearchMax {
				break
			}
			t := artists[p.TitleID]
			if t == nil {
				continue
			}
			al := LibraryAlbum{ID: p.ID, TitleID: p.TitleID, Name: p.Name, Artist: t.Name}
			if p.ReleaseDate != nil {
				al.Year = p.ReleaseDate.Year()
			}
			if rg := strings.ToLower(p.SourceIDs["musicbrainz"]); rg != "" {
				al.Image = musicArtPrefix + "album/" + rg
				names = append(names, AlbumName{MBID: rg, Name: p.Name, Artist: t.Name})
			}
			out = append(out, al)
		}
		pending = pending[:0]
		return nil
	}

	for _, p := range ps {
		if !FoldMatch(p.Name, words) {
			continue
		}
		pending = append(pending, p)
		if _, seen := artists[p.TitleID]; !seen && !queued[p.TitleID] {
			queued[p.TitleID] = true
			needIDs = append(needIDs, p.TitleID)
		}
		if len(needIDs) >= librarySearchMax || len(pending) >= librarySearchMax {
			if err := flush(); err != nil {
				return nil, err
			}
			if len(out) == librarySearchMax {
				break
			}
		}
	}
	if len(out) < librarySearchMax && len(pending) > 0 {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	// The covers come from the same chain and prefetch as Explore's rows.
	if h.AlbumNames != nil {
		h.AlbumNames(names)
	}
	return out, nil
}

// LibraryPeople are the people credited in visible Library titles whose
// names hold every folded word.
func (h *Handlers) LibraryPeople(r *http.Request, words []string, visible func(Title) bool) ([]LibraryPerson, error) {
	pre, args := FoldPrefilter("people", words)
	ts, err := database.Select[Title](r.Context(), h.Store.Read(), "titles", "state != 'removed' AND people != '[]'"+pre+" ORDER BY sort_name, id", args...)
	if err != nil {
		return nil, err
	}
	index := map[string]int{}
	out := []LibraryPerson{}
	for _, t := range ts {
		if !visible(t) {
			continue
		}
		for _, name := range t.People {
			if !FoldMatch(name, words) {
				continue
			}
			i, ok := index[name]
			if !ok {
				if len(out) == librarySearchMax {
					continue
				}
				i = len(out)
				index[name] = i
				out = append(out, LibraryPerson{Name: name, Titles: []LibraryPersonIn{}})
			}
			out[i].Titles = append(out[i].Titles, LibraryPersonIn{ID: t.ID, Name: t.Name, Kind: t.Kind})
		}
	}
	if len(out) > 0 {
		seen := map[int64]bool{}
		var ids []int64
		for _, p := range out {
			for _, t := range p.Titles {
				if !seen[t.ID] {
					seen[t.ID] = true
					ids = append(ids, t.ID)
				}
			}
		}
		if names := LocalNames(r, h.Metadata, h.Store.Read(), ids); len(names) > 0 {
			for i := range out {
				for j := range out[i].Titles {
					if n, ok := names[out[i].Titles[j].ID]; ok {
						out[i].Titles[j].Name = n
					}
				}
			}
		}
	}
	return out, nil
}

// Fold lowercases s and drops its accents ("Amélie" → "amelie").
func Fold(s string) string {
	var b strings.Builder
	for _, c := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, c) {
			b.WriteRune(unicode.ToLower(c))
		}
	}
	return b.String()
}

// FoldWords are the folded words of a query.
func FoldWords(s string) []string {
	return strings.FieldsFunc(Fold(s), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) })
}

// SplitYear takes a year off the end of search words: "Strike 2017" asks
// for Strike made in 2017. ok is false when the words end in no year, or
// hold nothing else ("2012" is a name, not a year to filter by).
func SplitYear(term string) (name string, year int, ok bool) {
	words := strings.Fields(term)
	if len(words) < 2 {
		return term, 0, false
	}
	last := words[len(words)-1]
	n, err := strconv.Atoi(strings.Trim(last, "()[]"))
	if err != nil || n < minSearchYear || n > maxSearchYear {
		return term, 0, false
	}
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(term), last))
	name = strings.TrimSpace(strings.TrimRight(name, "([-"))
	if name == "" {
		return term, 0, false
	}
	return name, n, true
}

// IDTerm reads search words that are one id: "tmdb:1399", "tvdb:121361",
// "tvmaze:82" or "imdb:tt0944947", and the "tmdbid:", "tvdbid:" and
// "imdbid:" spellings the older apps also take. kind comes back without
// "id" and lowercased; ok is false for anything else.
func IDTerm(term string) (kind, id string, ok bool) {
	k, v, found := strings.Cut(strings.TrimSpace(term), ":")
	k, v = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(k)), "id"), strings.TrimSpace(v)
	if !found || v == "" || strings.ContainsAny(v, " /?#") {
		return "", "", false
	}
	switch k {
	case "tmdb", "tvdb", "tvmaze":
		if _, err := strconv.ParseUint(v, 10, 64); err != nil {
			return "", "", false
		}
	case "imdb":
		v = strings.ToLower(v)
		if !strings.HasPrefix(v, "tt") {
			return "", "", false
		}
	default:
		return "", "", false
	}
	return k, v, true
}

// YearFirst moves the rows of year to the front, keeping each group's
// order: "Strike 2017" lists Strike of 2017 before every other row.
func YearFirst[T any](rows []T, year int, of func(T) int) []T {
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		if of(r) == year {
			out = append(out, r)
		}
	}
	for _, r := range rows {
		if of(r) != year {
			out = append(out, r)
		}
	}
	return out
}

// The years a search treats as a year: earlier and later figures ("2001" in
// a title, "10" in another) stay words.
const (
	minSearchYear = 1870
	maxSearchYear = 2099
)

// FoldPrefilter narrows a scan in SQL without changing what foldMatch
// keeps: a row whose column is plain ASCII must hold every ASCII query word
// (a word prefix is a substring of the lowercased text); rows with other
// characters (accents) are left to foldMatch.
func FoldPrefilter(col string, words []string) (string, []any) {
	var b strings.Builder
	var args []any
	for _, w := range words {
		if strings.IndexFunc(w, func(c rune) bool { return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') }) >= 0 {
			continue
		}
		b.WriteString(" AND instr(lower(" + col + "), ?) > 0")
		args = append(args, w)
	}
	if b.Len() == 0 {
		return "", nil
	}
	return " AND (" + col + " GLOB '*[^ -~]*' OR (1 = 1" + b.String() + "))", args
}

// FoldMatch: every query word starts a word of s, accents and case folded.
func FoldMatch(s string, words []string) bool {
	have := FoldWords(s)
	for _, w := range words {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) }) {
			return false
		}
	}
	return true
}
