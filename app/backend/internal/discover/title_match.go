package discover

import (
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// MatchRoutes registers the change of what a title is matched to.
func (h *TitleHandlers) MatchRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/titles/{id}/match", h.changeMatch)
}

func (h *TitleHandlers) changeMatch(w http.ResponseWriter, r *http.Request) {
	t, ok := h.TitleID(w, r)
	if !ok {
		return
	}
	const want = `send {"id": "tmdb:<number>"} for a movie, "tmdb:", "tvdb:" or "tvmaze:" for a show, "mbid:<id>" for an artist`
	var body struct {
		ID string `json:"id"`
	}
	if !webserver.Decode(w, r, &body, want) {
		return
	}
	if body.ID = strings.TrimSpace(body.ID); body.ID == "" {
		webserver.Fail(w, http.StatusBadRequest, want)
		return
	}
	if err := h.Library.ChangeMatch(r.Context(), t.ID, body.ID, h.Actor(r)); err != nil {
		if t.Kind == "artist" {
			h.MusicError(w, err)
		} else {
			h.ShowError(w, err)
		}
		return
	}
	if err := database.Get(r.Context(), h.Store.Read(), "titles", t.ID, &t); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	v, err := h.TitleView(r.Context(), t)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if h.Live {
		h.PublishTitleView(v)
	}
	FillTitleView(r, h.Metadata, &v, t.TrustedTMDB())
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"title": v})
}
