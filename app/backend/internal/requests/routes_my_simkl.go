package requests

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Simkl: the owner saves their Simkl app's client id under Settings
// > Outside lists; each person signs in with Simkl under My account. The
// person is always the one signed in here, never one named in the request.

// SimklRoutes registers the Simkl client id and My account Simkl routes
// (needs Secrets and SimklAuth).
func (h *OutsideListHandlers) SimklRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/settings/simkl-key", h.getSimklKey)
	m.HandleFunc("PUT /api/v1/settings/simkl-key", h.putSimklKey)
	m.HandleFunc("GET /api/v1/my/simkl", h.getMySimkl)
	m.HandleFunc("PUT /api/v1/my/simkl", h.putMySimkl)
	m.HandleFunc("POST /api/v1/my/simkl", h.startMySimkl)
	m.HandleFunc("POST /api/v1/my/simkl/check", h.checkMySimkl)
	m.HandleFunc("DELETE /api/v1/my/simkl", h.endMySimkl)
}

func (h *OutsideListHandlers) getSimklKey(w http.ResponseWriter, r *http.Request) {
	k, err := h.Secrets.Setting(r.Context(), metadata.SimklKeyGroup, metadata.SimklKeyName)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]string{"key": secrets.Mask(k)})
}

// putSimklKey saves the Simkl app's client id, or removes it when empty.
func (h *OutsideListHandlers) putSimklKey(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var body struct {
		Key *string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || body.Key == nil || len(*body.Key) > 512 || strings.ContainsAny(*body.Key, "\r\n") {
		webserver.Fail(w, http.StatusBadRequest, `send {"key": "<Simkl app client id>"}`)
		return
	}
	k := strings.TrimSpace(*body.Key)
	if err := h.Secrets.SetSetting(r.Context(), metadata.SimklKeyGroup, metadata.SimklKeyName, k, h.Actor(r)); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]string{"key": secrets.Mask(k)})
}

// mySimklView is My account's Simkl card.
type mySimklView struct {
	metadata.SimklStatus
	// Allowed: this account may use Simkl here (as for Trakt).
	Allowed bool `json:"allowed"`
}

func (h *OutsideListHandlers) mySimkl(r *http.Request) mySimklView {
	v := mySimklView{Allowed: mayUseTrakt(r)}
	if v.Allowed {
		v.SimklStatus = h.SimklAuth.Status(r.Context(), h.Actor(r).ID)
	}
	return v
}

func (h *OutsideListHandlers) getMySimkl(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, h.mySimkl(r))
}

func (h *OutsideListHandlers) mySimklGate(w http.ResponseWriter, r *http.Request) bool {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use Simkl here")
		return false
	}
	if h.SimklAuth.ClientID(r.Context()) == "" {
		webserver.Fail(w, http.StatusConflict, "the owner has not added a Simkl app under Settings › Lists & Tracking")
		return false
	}
	return true
}

func (h *OutsideListHandlers) putMySimkl(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !webserver.Decode(w, r, &body, `send {"on": true}`) || !h.mySimklGate(w, r) {
		return
	}
	if err := h.SimklAuth.SetOn(r.Context(), h.Actor(r).ID, body.On); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.traktChanged()
	h.getMySimkl(w, r)
}

func (h *OutsideListHandlers) startMySimkl(w http.ResponseWriter, r *http.Request) {
	if !h.mySimklGate(w, r) {
		return
	}
	by := h.Actor(r)
	code, err := h.SimklAuth.StartSignIn(r.Context(), by.ID, by)
	if err != nil {
		h.simklFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, code)
}

func (h *OutsideListHandlers) checkMySimkl(w http.ResponseWriter, r *http.Request) {
	if !h.mySimklGate(w, r) {
		return
	}
	state, err := h.SimklAuth.CheckSignIn(r.Context(), h.Actor(r).ID)
	if err != nil {
		h.simklFail(w, err)
		return
	}
	if state == metadata.TraktSignedIn {
		h.traktChanged()
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"state": state, "status": h.mySimkl(r)})
}

func (h *OutsideListHandlers) endMySimkl(w http.ResponseWriter, r *http.Request) {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use Simkl here")
		return
	}
	if err := h.SimklAuth.SignOut(r.Context(), h.Actor(r).ID); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.traktChanged()
	h.getMySimkl(w, r)
}

func (h *OutsideListHandlers) simklFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, metadata.ErrSimklNoApp), errors.Is(err, metadata.ErrSimklNoSignIn):
		webserver.Fail(w, http.StatusConflict, err.Error())
	default:
		webserver.Fail(w, http.StatusBadGateway, err.Error())
	}
}
