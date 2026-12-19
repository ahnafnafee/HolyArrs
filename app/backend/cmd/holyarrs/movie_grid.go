package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func (a *handlers) movieKeys(r *http.Request) ([]mediafiles.MovieGridKey, error) {
	if !a.partIsOn(parts.Movies) && (a.s.Parts == nil || !a.s.Parts.SafeMode) {
		return nil, nil
	}
	keys, err := mediafiles.MovieGridKeys(r.Context(), a.s.Store)
	if err != nil || metadata.TextLanguage(r) == "en" {
		return keys, err
	}
	ids := make([]int64, len(keys))
	for i, k := range keys {
		ids[i] = k.ID
	}
	local := mediafiles.LocalNames(r, a.s.Metadata, a.s.Store.Reader(r.Context()), ids)
	for i := range keys {
		if n := local[keys[i].ID]; n != "" {
			keys[i].Name = n
		}
	}
	return keys, nil
}

type movieHeading struct {
	Type  string `json:"type"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}
type movieEntry struct {
	title int64
	head  *movieHeading
}

func movieEntries(ms []*movieRecord, groups map[int64]string, q url.Values, lang string) []movieEntry {
	out := make([]movieEntry, 0, len(ms))
	if q.Get("group") != "series" {
		for _, m := range ms {
			out = append(out, movieEntry{title: m.ID})
		}
		return out
	}
	bySet := map[int64][]int64{}
	for _, m := range ms {
		bySet[m.collection] = append(bySet[m.collection], m.ID)
	}
	keys := make([]int64, 0, len(bySet))
	for k := range bySet {
		if k != 0 {
			keys = append(keys, k)
		}
	}
	c := collate.New(language.Make(lang))
	slices.SortFunc(keys, func(x, y int64) int { return cmp.Or(c.CompareString(groups[x], groups[y]), cmp.Compare(x, y)) })
	if len(bySet[0]) > 0 {
		keys = append(keys, 0)
	}
	only := q.Get("missing") == "only"
	complete := map[int64]bool{}
	for _, v := range strings.Split(q.Get("complete"), ",") {
		id, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			complete[id] = true
		}
	}
	for _, k := range keys {
		members := bySet[k]
		if only && (k == 0 || complete[k]) {
			continue
		}
		out = append(out, movieEntry{head: &movieHeading{Type: "head", ID: k, Name: groups[k], Count: len(members)}})
		if !only {
			for _, id := range members {
				out = append(out, movieEntry{title: id})
			}
		}
	}
	return out
}
func movieView(r *http.Request, q url.Values, entries []movieEntry, ms []*movieRecord, viewer metadata.View) string {
	canonical := url.Values{}
	for key, v := range q {
		if !slices.Contains([]string{"mode", "offset", "limit", "view", "locate", "letter"}, key) {
			canonical[key] = v
		}
	}
	h := sha256.New()
	var id [8]byte
	write := func(n int64) { binary.BigEndian.PutUint64(id[:], uint64(n)); h.Write(id[:]) }
	// Members still participate when the view displays only collection headings.
	for _, m := range ms {
		write(m.ID)
	}
	write(0)
	for _, entry := range entries {
		if entry.head != nil {
			write(-1)
			write(entry.head.ID)
			write(int64(entry.head.Count))
		} else {
			write(entry.title)
		}
	}
	who, _ := webserver.From(r.Context())
	return webserver.TagFor(canonical.Encode(), hex.EncodeToString(h.Sum(nil)), strconv.FormatInt(who.UserID, 10), who.Role, strconv.FormatInt(who.KeyID, 10), strconv.FormatBool(who.Has(webserver.PermManageLibrary)), strconv.FormatBool(who.Has(webserver.PermApprove)), metadata.TextLanguage(r), viewer.Max, strings.Join(viewer.Hidden, ","))
}

type movieGridResult struct {
	body   map[string]any
	stable bool
}

func (a *handlers) movieGrid(r *http.Request) (movieGridResult, int, error) {
	q := r.URL.Query()
	offset, limit, err := gridQuery(q)
	if err != nil {
		return movieGridResult{}, http.StatusBadRequest, err
	}
	if q.Get("mode") == "ids" && !discover.SeesLibraryDetail(r.Context()) {
		return movieGridResult{}, http.StatusForbidden, errors.New("library management permission required")
	}
	paging := q.Get("mode") == ""
	rev, _ := r.Context().Value(movieRevisionKey{}).(string)
	key := ""
	if paging {
		key = movieOrderKey(rev, a.movieViewerKey(r), q)
	}
	order := movieOrderCache.get(key)
	if order == nil || key == "" {
		var result *movieGridResult
		var status int
		order, result, status, err = a.movieOrderFor(r, q)
		if err != nil || result != nil {
			if result != nil {
				return *result, status, err
			}
			return movieGridResult{}, status, err
		}
		if key != "" {
			movieOrderCache.put(key, order)
		}
	}
	entries, view := order.entries, order.view
	if q.Has("view") && q.Get("view") != view {
		return movieGridResult{}, http.StatusConflict, errors.New("grid order changed")
	}
	body := map[string]any{"entry_total": len(entries), "kind_total": order.kindTotal, "matched_titles": order.matched, "view": view}
	locate, _ := strconv.ParseInt(q.Get("locate"), 10, 64)
	if order.letters != nil {
		body["letters"] = order.letters
		if q.Has("letter") {
			locate = order.letters[q.Get("letter")]
		}
	}
	if q.Has("locate") || q.Has("letter") {
		pos := slices.IndexFunc(entries, func(e movieEntry) bool { return locate != 0 && e.title == locate })
		body["position"] = pos
		if pos >= 0 {
			offset = pos / limit * limit
		}
	}
	start := min(offset, len(entries))
	page := entries[start : start+min(limit, len(entries)-start)]
	ids := make([]int64, 0, len(page))
	for _, entry := range page {
		if entry.head == nil {
			ids = append(ids, entry.title)
		}
	}
	rows := []gridTitle{}
	if len(ids) > 0 {
		titles, err := mediafiles.MoviesByOrderedIDs(r.Context(), a.s.Store, ids)
		if err != nil {
			return movieGridResult{}, http.StatusInternalServerError, err
		}
		_, rows, err = a.buildTitleRows(r, titles, mediafiles.SelectTitleIDs(titles), "movie", true)
		if err != nil {
			return movieGridResult{}, http.StatusInternalServerError, err
		}
		if len(rows) != len(ids) {
			return movieGridResult{}, http.StatusConflict, errors.New("grid order changed")
		}
	}
	mixed := make([]any, 0, len(page))
	n := 0
	for _, entry := range page {
		if entry.head != nil {
			mixed = append(mixed, entry.head)
		} else {
			mixed = append(mixed, rows[n])
			n++
		}
	}
	body["entries"] = mixed
	body["limit"] = limit
	body["offset"] = offset
	return movieGridResult{body: body, stable: movieGridRowsStable(rows)}, http.StatusOK, nil
}

type movieCopySelection struct {
	FileID    int64 `json:"file_id"`
	VersionID int64 `json:"version_id"`
}
type movieSelection struct {
	ID    int64               `json:"id"`
	Name  string              `json:"name"`
	Later bool                `json:"later"`
	Copy  *movieCopySelection `json:"copy,omitempty"`
}

// movieOrderFor reads, filters and orders every visible movie. Facet and
// selection modes answer here directly (result is set).
func (a *handlers) movieOrderFor(r *http.Request, q url.Values) (order *movieOrder, result *movieGridResult, status int, err error) {
	fail := func(code int, e error) (*movieOrder, *movieGridResult, int, error) { return nil, nil, code, e }
	done := func(body map[string]any) (*movieOrder, *movieGridResult, int, error) {
		return nil, &movieGridResult{body: body}, http.StatusOK, nil
	}
	keys, err := a.movieKeys(r)
	if err != nil {
		return fail(http.StatusInternalServerError, err)
	}
	viewer := a.kidMax(r)
	records := make([]movieRecord, 0, len(keys))
	for _, k := range keys {
		if viewer.Allows("movie", k.Rating) {
			records = append(records, movieRecord{MovieGridKey: k, sortName: movieSortName(k.Name)})
		}
	}
	query := strings.TrimSpace(q.Get("q"))
	var indexed map[int64]bool
	if query != "" {
		indexed, err = mediafiles.MovieGridSearchIDs(r.Context(), a.s.Store, query)
		if errors.Is(err, mediafiles.ErrTitleSearchQuery) {
			return nil, nil, http.StatusBadRequest, err
		}
		if err != nil {
			return fail(http.StatusInternalServerError, err)
		}
	}
	names, err := a.movieFacts(r, q, records)
	if err != nil {
		return fail(http.StatusInternalServerError, err)
	}
	filter := movieFilterFor(q)
	words := strings.FieldsFunc(gridLower(query), gridSpace)
	searched := make([]*movieRecord, 0, len(records))
	matched := make([]*movieRecord, 0, len(records))
	missing, better := 0, 0
	for i := range records {
		m := &records[i]
		if q.Get("mode") == "facets" {
			s := m.statusAt(filter.folder)
			if s["missing"] {
				missing++
			}
			if s["better"] {
				better++
			}
		}
		if len(words) > 0 && !indexed[m.ID] {
			name := gridLower(m.Name)
			year := ""
			if m.Year != nil {
				year = strconv.Itoa(*m.Year)
			}
			if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(name, w) && w != year }) {
				continue
			}
		}
		if q.Get("mode") == "facets" {
			searched = append(searched, m)
		}
		if filter.passes(m, "") {
			matched = append(matched, m)
		}
	}
	orderMovies(matched, q)
	entries := movieEntries(matched, names, q, metadata.TextLanguage(r))
	view := movieView(r, q, entries, matched, viewer)
	if q.Has("view") && q.Get("view") != view {
		return fail(http.StatusConflict, errors.New("grid order changed"))
	}
	body := map[string]any{"entry_total": len(entries), "kind_total": len(records), "matched_titles": len(matched), "view": view}
	switch q.Get("mode") {
	case "facets":
		body["counts"], body["askers"] = movieFacets(searched, filter)
		body["missing_count"] = missing
		body["better_count"] = better
		return done(body)
	case "ids":
		ids := make([]int64, 0, len(matched))
		selection := make([]movieSelection, 0, len(matched))
		for _, m := range matched {
			ids = append(ids, m.ID)
			s := movieSelection{ID: m.ID, Name: m.Name, Later: m.later()}
			if c := m.copy; c != nil && !c.Protected {
				s.Copy = &movieCopySelection{c.FileID, c.VersionID}
			}
			selection = append(selection, s)
		}
		body["ids"] = ids
		body["selection"] = selection
		return done(body)
	}
	order = &movieOrder{entries: entries, view: view, kindTotal: len(records), matched: len(matched)}
	if q.Get("sort") == "name" && q.Get("group") != "series" {
		letters := map[string]int64{}
		for _, m := range matched {
			l := gridLetter(m.sortName)
			if letters[l] == 0 || q.Get("dir") == "desc" {
				letters[l] = m.ID
			}
		}
		order.letters = letters
	}
	return order, nil, http.StatusOK, nil
}
