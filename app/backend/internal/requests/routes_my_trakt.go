package requests

import (
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// My account's Trakt card: each person signs in with Trakt on their
// own, with the owner's Trakt app, and chooses whether what they watch
// there counts as watched for them. The person is always the one signed
// in here, never one named in the request.

// MyTraktRoutes registers the My account Trakt routes (needs TraktAuth).
func (h *OutsideListHandlers) MyTraktRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/my/trakt", h.getMyTrakt)
	m.HandleFunc("PUT /api/v1/my/trakt", h.putMyTrakt)
	m.HandleFunc("POST /api/v1/my/trakt", h.startMyTrakt)
	m.HandleFunc("POST /api/v1/my/trakt/check", h.checkMyTrakt)
	m.HandleFunc("DELETE /api/v1/my/trakt", h.endMyTrakt)
}

// myTraktView is My account's Trakt card.
type myTraktView struct {
	metadata.TraktStatus
	// Allowed: this account may use Trakt here; restricted accounts and
	// Kids may not, like the Plex watchlist.
	Allowed bool `json:"allowed"`
}

// mayUseTrakt says whether the caller may have a Trakt sign-in: a person
// who may ask for titles, not a Kid, and not a plugin.
func mayUseTrakt(r *http.Request) bool {
	who, ok := webserver.From(r.Context())
	if !ok || who.UserID == 0 {
		return false // no signed-in person: nobody's sign-in to act on
	}
	kid := who.Role == "member" && who.MaxRating != ""
	return who.Has(webserver.PermAsk) && !kid && who.PluginID == "" && who.Via != "plugin"
}

func (h *OutsideListHandlers) myTrakt(r *http.Request) myTraktView {
	v := myTraktView{Allowed: mayUseTrakt(r)}
	if !v.Allowed {
		return v
	}
	v.TraktStatus = h.TraktAuth.Status(r.Context(), h.Actor(r).ID)
	return v
}

func (h *OutsideListHandlers) getMyTrakt(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, h.myTrakt(r))
}

// myTraktGate refuses a restricted account, and a sign-in before the
// owner saved the Trakt app's client id.
func (h *OutsideListHandlers) myTraktGate(w http.ResponseWriter, r *http.Request) bool {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use Trakt here")
		return false
	}
	if h.TraktAuth.ClientID(r.Context()) == "" {
		webserver.Fail(w, http.StatusConflict, "the owner has not added a Trakt app under Settings › Lists & Tracking")
		return false
	}
	return true
}

// putMyTrakt turns "Bring in what I watch elsewhere" on or off.
func (h *OutsideListHandlers) putMyTrakt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !webserver.Decode(w, r, &body, `send {"on": true}`) || !h.myTraktGate(w, r) {
		return
	}
	if err := h.TraktAuth.SetOn(r.Context(), h.Actor(r).ID, body.On); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.traktChanged()
	h.getMyTrakt(w, r)
}

// startMyTrakt asks Trakt for a code the person types at trakt.tv/activate.
func (h *OutsideListHandlers) startMyTrakt(w http.ResponseWriter, r *http.Request) {
	if !h.myTraktGate(w, r) {
		return
	}
	by := h.Actor(r)
	code, err := h.TraktAuth.StartSignIn(r.Context(), by.ID, by)
	if err != nil {
		h.traktFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, code)
}

// checkMyTrakt asks Trakt whether the person approved their code.
func (h *OutsideListHandlers) checkMyTrakt(w http.ResponseWriter, r *http.Request) {
	if !h.myTraktGate(w, r) {
		return
	}
	state, err := h.TraktAuth.CheckSignIn(r.Context(), h.Actor(r).ID, false)
	if err != nil {
		h.traktFail(w, err)
		return
	}
	if state == metadata.TraktSignedIn {
		h.traktChanged()
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"state": state, "status": h.myTrakt(r)})
}

// endMyTrakt signs the person out of Trakt; their Trakt watched marks go at
// the next watch history read.
func (h *OutsideListHandlers) endMyTrakt(w http.ResponseWriter, r *http.Request) {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use Trakt here")
		return
	}
	if err := h.TraktAuth.SignOut(r.Context(), h.Actor(r).ID, h.Actor(r)); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.traktChanged()
	h.getMyTrakt(w, r)
}
