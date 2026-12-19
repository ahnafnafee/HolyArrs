package main

import (
	"context"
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

// movieRevision follows every main database write except queue and sign-in
// bookkeeping (Store.HomeTag, #2283). Translated names live in the provider
// cache, so other languages also change with the minute, as Home does (#2287).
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
		fmt.Sprintf("%t:%d:%s:%d:%t:%t:%s", signed, who.UserID, who.Role, who.KeyID, who.Has(webserver.PermManageLibrary), who.Has(webserver.PermApprove), strings.Join(who.HiddenParts, ",")),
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

func (a *handlers) cachedMovieGrid(w http.ResponseWriter, r *http.Request) {
	webserver.CacheHeaders(w, "", true)
	key := a.moviePageCacheKey(r)
	if key != "" && webserver.Unchanged(w, r, key) {
		return
	}

	result, status, err := a.readMovieGrid(r)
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
	if result.stable && key != "" && key == a.moviePageCacheKey(r) {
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
