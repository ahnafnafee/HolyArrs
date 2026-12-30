package main

import (
	"net/http"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const maxNewestTitles = 50

// listNewestTitles writes GET /api/v1/titles?newest=N: the posters on
// the Settings home, without reading the whole Library for them (#2359).
func (a *handlers) listNewestTitles(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("newest"))
	if err != nil || n < 1 || n > maxNewestTitles {
		webserver.Fail(w, http.StatusBadRequest, "newest must be a number from 1 to "+strconv.Itoa(maxNewestTitles))
		return
	}
	titles, err := mediafiles.NewestPosters(r.Context(), a.s.Store, n, func(t mediafiles.Title) bool {
		if p, ok := parts.ForTitleKind(t.Kind); ok && !a.partIsOn(p) && !a.s.Parts.SafeMode {
			return false // its part is off: hidden, as in the full list
		}
		return a.titleAllowed(r, t) // above a Kid's age-rating limit is hidden
	})
	if err != nil {
		if r.Context().Err() == nil {
			webserver.Internal(w, "api", err)
		}
		return
	}
	webserver.WriteTaggedJSON(w, r, map[string]any{"titles": titles})
}
