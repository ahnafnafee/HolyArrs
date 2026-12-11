package storage

import (
	"errors"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// maxDays bounds "the last N days" (about ten years).
const maxDays = 3650

// Routes adds the Storage routes. They are the owner's (the permission
// table says so): clearing History or the stored answers affects everyone.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/storage", func(w http.ResponseWriter, r *http.Request) {
		rep, err := s.Report(r.Context())
		if err != nil {
			webserver.Internal(w, "storage", err)
			return
		}
		webserver.WriteJSONNoStore(w, http.StatusOK, rep)
	})
	mux.HandleFunc("PUT /api/v1/storage/limits", func(w http.ResponseWriter, r *http.Request) {
		var in Limits
		if !webserver.Decode(w, r, &in, `send {"artwork_gb": 5, "metadata_mb": 1024, "history_routine_days": 30}`) {
			return
		}
		if err := s.SetLimits(r.Context(), in, webserver.Actor(r.Context())); err != nil {
			if errors.Is(err, ErrLimit) {
				webserver.Fail(w, http.StatusBadRequest, err.Error())
				return
			}
			webserver.Internal(w, "storage", err)
			return
		}
		rep, err := s.Report(r.Context())
		if err != nil {
			webserver.Internal(w, "storage", err)
			return
		}
		webserver.WriteJSONNoStore(w, http.StatusOK, rep)
	})
	mux.HandleFunc("POST /api/v1/storage/clear", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Part string `json:"part"`
			// Days is how many of the latest days to clear; 0 clears the whole part.
			Days int `json:"days"`
		}
		if !webserver.Decode(w, r, &in, `send {"part": "metadata", "days": 0}`) {
			return
		}
		if in.Days < 0 || in.Days > maxDays {
			webserver.Fail(w, http.StatusBadRequest, "days is 0 (everything) or a whole number up to 3650")
			return
		}
		n, err := s.Clear(r.Context(), in.Part, in.Days)
		if errors.Is(err, ErrPart) {
			webserver.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			webserver.Internal(w, "storage", err)
			return
		}
		webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"cleared": n})
	})
	mux.HandleFunc("POST /api/v1/storage/compact", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Compact(r.Context()); err != nil {
			if errors.Is(err, ErrNoRoom) {
				webserver.Fail(w, http.StatusInsufficientStorage, err.Error())
				return
			}
			webserver.Internal(w, "storage", err)
			return
		}
		webserver.WriteJSONNoStore(w, http.StatusOK, map[string]any{"ok": true})
	})
}
