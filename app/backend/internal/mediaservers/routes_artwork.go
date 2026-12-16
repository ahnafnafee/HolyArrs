package mediaservers

import (
	"encoding/json"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// artworkSettings is the owner's "Posters and artwork" choice.
type artworkSettings struct {
	Mode string `json:"mode"`
}

// getArtwork is the Plex posters and artwork choice.
func (h *Handlers) getArtwork(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, artworkSettings{ReadArtworkMode(r.Context(), h.Store.Read())})
}

// putArtwork saves the choice and starts copying.
func (h *Handlers) putArtwork(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var in artworkSettings
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
	if err != nil || (in.Mode != ArtworkOff && in.Mode != ArtworkFromPlex && in.Mode != ArtworkToPlex) {
		webserver.Fail(w, http.StatusBadRequest, `send {"mode": "off"}, "from_plex" or "to_plex"`)
		return
	}
	if err := SaveArtworkMode(r.Context(), h.Store, in.Mode, actorOf(r)); err != nil {
		internalError(w, err)
		return
	}
	if in.Mode != ArtworkOff {
		h.Linker.ArtworkSoon()
	}
	webserver.WriteJSON(w, http.StatusOK, in)
}
