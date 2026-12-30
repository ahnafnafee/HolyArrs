package library

import (
	"errors"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// checkDisk answers how a Library folder's records differ from its disk.
func (h *OrganiseHandlers) checkDisk(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rep, err := h.Lib.CheckDisk(r.Context(), id)
	if err != nil {
		h.Fail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, rep)
}

// fixDisk corrects the records the owner confirmed.
func (h *OrganiseHandlers) fixDisk(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body DiskFix
	if !webserver.Decode(w, r, &body, `send {"missing": [<file id>, ...], "present": [<file id>, ...], "look_again": [<file id>, ...], "remove": [<title id>, ...]}`) {
		return
	}
	if n := len(body.Missing) + len(body.Present) + len(body.LookAgain) + len(body.Remove); n == 0 || n > 4*diskListMax {
		webserver.Fail(w, http.StatusBadRequest, `send {"missing": [<file id>, ...], "present": [<file id>, ...], "look_again": [<file id>, ...], "remove": [<title id>, ...]}`)
		return
	}
	res, err := h.Lib.FixDisk(r.Context(), id, body, h.actor(r))
	switch {
	case errors.Is(err, ErrNotMounted):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case err != nil:
		h.Fail(w, err)
	default:
		webserver.WriteJSON(w, http.StatusOK, res)
	}
}
