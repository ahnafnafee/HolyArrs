package mediafiles

import (
	"net/http"
	"os"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// trailerView is a title's saved trailer: state "" (not looked at), saving,
// saved, present, none or failed.
type trailerView struct {
	State  string `json:"state"`
	Height int    `json:"height,omitempty"`
	// Can says there are files here to put a trailer beside.
	Can bool `json:"can"`
}

// TrailerRoutes serves the saved-trailer settings and a title's button.
type TrailerRoutes struct {
	Store *database.Store
	Queue *jobs.Queue
}

// Routes registers the saved-trailer routes.
func (h TrailerRoutes) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/settings/trailers", h.getSettings)
	m.HandleFunc("PUT /api/v1/settings/trailers", h.putSettings)
	m.HandleFunc("GET /api/v1/titles/{id}/trailer", h.getTitle)
	m.HandleFunc("POST /api/v1/titles/{id}/trailer", h.saveTitle)
}

func (h TrailerRoutes) getSettings(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, ReadTrailerSettings(r.Context(), h.Store))
}

func (h TrailerRoutes) putSettings(w http.ResponseWriter, r *http.Request) {
	in := ReadTrailerSettings(r.Context(), h.Store)
	if !webserver.Decode(w, r, &in, `send {"movies": true, "shows": false, "quality": 1080, "language": ""}`) {
		return
	}
	if (in.Quality != 720 && in.Quality != 1080 && in.Quality != 2160) || !trailerLanguage.MatchString(in.Language) {
		webserver.Fail(w, http.StatusBadRequest, "quality must be 720, 1080 or 2160, language two letters or empty")
		return
	}
	if err := SaveTrailerSettings(r.Context(), h.Store, in, webserver.RequestActor(r)); err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "could not save the setting")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, in)
}

func (h TrailerRoutes) view(w http.ResponseWriter, r *http.Request, status int) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		webserver.Fail(w, http.StatusNotFound, "no such title")
		return
	}
	db := h.Store.Read()
	s, _, err := readSavedTrailer(r.Context(), db, id)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "could not read the trailer")
		return
	}
	_, can, err := readTrailerTitle(r.Context(), db, id)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "could not read the trailer")
		return
	}
	// A file deleted or moved since is no longer there to show.
	if s.State == "saved" || s.State == "present" {
		if _, err := os.Stat(s.Path); err != nil {
			s = savedTrailer{}
		}
	}
	webserver.WriteJSON(w, status, trailerView{State: s.State, Height: s.Height, Can: can})
}

func (h TrailerRoutes) getTitle(w http.ResponseWriter, r *http.Request) {
	h.view(w, r, http.StatusOK)
}

func (h TrailerRoutes) saveTitle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		webserver.Fail(w, http.StatusNotFound, "no such title")
		return
	}
	ctx := r.Context()
	if _, can, err := readTrailerTitle(ctx, h.Store.Read(), id); err != nil || !can {
		webserver.Fail(w, http.StatusConflict, "this title has no files to put a trailer beside")
		return
	}
	s, _, err := readSavedTrailer(ctx, h.Store.Read(), id)
	if err == nil {
		s.State = "saving"
		err = writeSavedTrailer(ctx, h.Store, id, s)
	}
	if err == nil {
		_, _, err = h.Queue.Enqueue(ctx, KindSaveTrailer, &database.Subject{Type: "title", ID: id}, nil,
			KindSaveTrailer+":"+strconv.FormatInt(id, 10), webserver.RequestActor(r))
	}
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "could not start the download")
		return
	}
	h.view(w, r, http.StatusAccepted)
}
