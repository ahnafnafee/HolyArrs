package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// movieRevision follows every main database write except queue, sign-in and
// provider cache bookkeeping (Store.HomeTag). Translated names live in the
// provider cache, so other languages also change with the minute, as Home does.
func (a *handlers) movieRevision(r *http.Request) string {
	rev := a.s.Store.HomeTag()
	if rev == "" {
		return ""
	}
	if metadata.TextLanguage(r) != "en" {
		rev += ":" + strconv.FormatInt(time.Now().UTC().Truncate(time.Minute).Unix(), 10)
	}
	return rev
}

// movieViewerKey holds everything about the caller that changes what the grid shows.
func (a *handlers) movieViewerKey(r *http.Request) string {
	who, signed := webserver.From(r.Context())
	kid := a.kidMax(r)
	safeMode := a.s.Parts != nil && a.s.Parts.SafeMode
	return webserver.TagFor(
		fmt.Sprintf("%t:%d:%s:%d:%t:%t:%t:%t:%s", signed, who.UserID, who.Role, who.KeyID, who.IsPlugin(), who.Has(webserver.PermManageLibrary), who.Has(webserver.PermApprove), routeUsable(r, "GET /api/v1/library/watched-by-anyone"), strings.Join(who.HiddenParts, ",")),
		kid.Max+":"+strings.Join(kid.Hidden, ","),
		metadata.TextLanguage(r),
		fmt.Sprintf("%t:%t:%t", safeMode, a.partIsOn(parts.Movies), a.partIsOn(parts.Subtitles)),
	)
}

// These plain movie queries depend only on main database rows, caller access
// and the current parts. Filters can depend on time or separately refreshed
// services, so they use the content hash instead.
func (a *handlers) moviePageCacheKey(r *http.Request) string {
	q := r.URL.Query()
	for k := range q {
		switch k {
		case "kind", "offset", "limit", "view", "sort", "dir", "q":
		default:
			return ""
		}
	}
	switch q.Get("sort") {
	case "", "added", "name", "year":
	default:
		return ""
	}
	rev := a.movieRevision(r)
	if rev == "" {
		return ""
	}
	return webserver.TagFor("movie-grid", rev, r.URL.RawQuery, a.movieViewerKey(r))
}

func (a *handlers) movieFacetsPageKey(r *http.Request) string {
	q := r.URL.Query()
	if q.Get("mode") != "facets" {
		return ""
	}
	if _, _, err := gridQuery(q); err != nil {
		return ""
	}
	rev := a.movieRevision(r)
	if rev == "" {
		return ""
	}
	for _, k := range []string{"offset", "limit", "locate", "letter"} {
		q.Del(k)
	}
	return webserver.TagFor("movie-grid-facets", rev, q.Encode(), a.movieViewerKey(r))
}

func (a *handlers) movieGridCacheKey(r *http.Request) string {
	if r.URL.Query().Get("mode") == "facets" {
		return a.movieFacetsPageKey(r)
	}
	return a.moviePageCacheKey(r)
}

func (a *handlers) cachedMovieFacets(r *http.Request) (movieGridResult, int, error, bool) {
	q := r.URL.Query()
	if q.Get("mode") != "facets" {
		return movieGridResult{}, 0, nil, false
	}
	if _, _, err := gridQuery(q); err != nil {
		return movieGridResult{}, http.StatusBadRequest, err, true
	}
	rev := a.movieRevision(r)
	if rev == "" {
		return movieGridResult{}, 0, nil, false
	}
	viewer := a.movieViewerKey(r)
	facets := movieFacetCache.get(movieFacetKey(rev, viewer, q))
	if facets == nil {
		return movieGridResult{}, 0, nil, false
	}
	order := movieOrderCache.get(movieOrderKey(rev, viewer, q))
	if order == nil {
		return movieGridResult{}, 0, nil, false
	}
	if q.Has("view") && q.Get("view") != order.view {
		return movieGridResult{}, http.StatusConflict, errors.New("grid order changed"), true
	}
	return movieGridResult{body: movieFacetBody(order, facets), stable: true}, http.StatusOK, nil, true
}

func (a *handlers) cachedMovieGrid(w http.ResponseWriter, r *http.Request) {
	webserver.CacheHeaders(w, "", true)
	key := a.movieGridCacheKey(r)
	if key != "" && webserver.Unchanged(w, r, key) {
		return
	}

	result, status, err, hit := a.cachedMovieFacets(r)
	if !hit {
		result, status, err = a.readMovieGrid(r)
	}
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if status == http.StatusInternalServerError {
			webserver.Internal(w, "api", err)
		} else {
			webserver.Fail(w, status, err.Error())
		}
		return
	}
	if result.stable && key != "" && key == a.movieGridCacheKey(r) {
		webserver.WriteKeyedJSON(w, r, key, result.body)
		return
	}
	webserver.WriteTaggedJSON(w, r, result.body)
}

// Finish the snapshot before encoding or transferring a response to a slow client.
func (a *handlers) readMovieGrid(r *http.Request) (movieGridResult, int, error) {
	before := a.movieRevision(r)
	ctx, closeRead, err := a.s.Store.BeginRead(r.Context())
	if err != nil {
		return movieGridResult{}, http.StatusInternalServerError, err
	}
	defer closeRead()
	if err := a.s.Store.PinRead(ctx); err != nil {
		return movieGridResult{}, http.StatusInternalServerError, err
	}
	// The kept order may be used only when the snapshot is at that revision.
	if before != "" && before == a.movieRevision(r) {
		ctx = context.WithValue(ctx, movieRevisionKey{}, before)
	}
	return a.movieGrid(r.WithContext(ctx))
}

// A chosen slot's reason can change at its wait deadline without a write.
// Its content hash still supports revalidation after building the page.
func movieGridRowsStable(rows []gridTitle) bool {
	for _, row := range rows {
		for _, slot := range row.Slots {
			if slot.State == string(mediafiles.SlotChosen) {
				return false
			}
		}
	}
	return true
}
