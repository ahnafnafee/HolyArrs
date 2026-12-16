package requests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// WetrakrHandlers are the WeTrakr routes: the owner's app key (Request
// rules) and each person's own sign-in and switches (My account). The person
// is always the one signed in, never one named in the request.
type WetrakrHandlers struct {
	Store *database.Store
	Queue *jobs.Queue
	// Wetrakr gives the sync (read per call; nil: none).
	Wetrakr func() *Wetrakr
	Actor   func(r *http.Request) database.Actor
}

// Routes registers the WeTrakr routes.
func (h *WetrakrHandlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/settings/wetrakr", h.ready(h.getApp))
	m.HandleFunc("PUT /api/v1/settings/wetrakr", h.ready(h.putApp))
	m.HandleFunc("GET /api/v1/my/wetrakr", h.ready(h.getMine))
	m.HandleFunc("PUT /api/v1/my/wetrakr", h.ready(h.putMine))
	m.HandleFunc("POST /api/v1/my/wetrakr", h.ready(h.start))
	m.HandleFunc("DELETE /api/v1/my/wetrakr", h.ready(h.end))
	m.HandleFunc("POST /api/v1/my/wetrakr/check", h.ready(h.check))
	m.HandleFunc("POST /api/v1/my/wetrakr/sync", h.ready(h.syncNow))
}

func (h *WetrakrHandlers) ready(next func(http.ResponseWriter, *http.Request, *Wetrakr)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wt := h.Wetrakr()
		if wt == nil {
			webserver.Fail(w, http.StatusServiceUnavailable, "HolyArrs is still starting; try again")
			return
		}
		next(w, r, wt)
	}
}

// wetrakrApp is the owner's app as Request rules shows it; it never holds
// the secret.
type wetrakrApp struct {
	ClientID  string `json:"client_id"`
	HasSecret bool   `json:"has_secret"`
}

func (h *WetrakrHandlers) getApp(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	webserver.WriteJSON(w, http.StatusOK, wetrakrApp{ClientID: wt.ClientID(r.Context()), HasSecret: wt.HasSecret(r.Context())})
}

func (h *WetrakrHandlers) putApp(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var body struct {
		ClientID     *string `json:"client_id"`
		ClientSecret *string `json:"client_secret"`
	}
	bad := func(s *string) bool { return s != nil && (len(*s) > 512 || strings.ContainsAny(*s, "\r\n")) }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || bad(body.ClientID) || bad(body.ClientSecret) {
		webserver.Fail(w, http.StatusBadRequest, `send {"client_id": "<WeTrakr app key>"}; "" removes it`)
		return
	}
	if err := wt.SetApp(r.Context(), body.ClientID, body.ClientSecret, h.Actor(r)); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.getApp(w, r, wt)
}

// myWetrakr is My account's WeTrakr card.
type myWetrakr struct {
	// Allowed: this account may use WeTrakr here (a person who may ask, not
	// a Kid); On: the owner added a WeTrakr app key.
	Allowed   bool            `json:"allowed"`
	On        bool            `json:"on"`
	SignedIn  bool            `json:"signed_in"`
	Username  string          `json:"username,omitempty"`
	Waiting   bool            `json:"waiting"`
	Movies    bool            `json:"movies"`
	Shows     bool            `json:"shows"`
	Add       bool            `json:"add"`
	CheckedAt *time.Time      `json:"checked_at,omitempty"`
	Error     string          `json:"error,omitempty"`
	Items     []WatchlistItem `json:"items"`
}

func (h *WetrakrHandlers) view(ctx context.Context, r *http.Request, wt *Wetrakr) (myWetrakr, error) {
	v := myWetrakr{Allowed: mayUseTrakt(r), Items: []WatchlistItem{}}
	if !v.Allowed {
		return v, nil
	}
	uid := h.Actor(r).ID
	v.On = wt.ClientID(ctx) != ""
	p, err := readWetrakrPerson(ctx, h.Store.Read(), uid)
	if err != nil {
		return v, err
	}
	v.SignedIn, v.Username, v.Waiting = p.secret > 0, p.username, wt.Waiting(uid)
	v.Movies, v.Shows, v.Add = p.movies, p.shows, p.add
	v.CheckedAt, v.Error = p.checkedAt, p.problem
	v.Items, err = readWetrakrItems(ctx, h.Store.Read(), uid)
	return v, err
}

func (h *WetrakrHandlers) getMine(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	v, err := h.view(r.Context(), r, wt)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, v)
}

// gate refuses an account that may not use WeTrakr, and any call before the
// owner added the app key.
func (h *WetrakrHandlers) gate(w http.ResponseWriter, r *http.Request, wt *Wetrakr) bool {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use WeTrakr here")
		return false
	}
	if wt.ClientID(r.Context()) == "" {
		webserver.Fail(w, http.StatusConflict, ErrWetrakrNoApp.Error())
		return false
	}
	return true
}

// failed answers a sign-in step that did not work.
func wetrakrFail(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, ErrWetrakrNoApp) || errors.Is(err, ErrWetrakrNoSignIn) {
		status = http.StatusConflict
	}
	webserver.Fail(w, status, err.Error())
}

func (h *WetrakrHandlers) start(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	if !h.gate(w, r, wt) {
		return
	}
	by := h.Actor(r)
	code, err := wt.StartSignIn(r.Context(), by.ID, by)
	if err != nil {
		wetrakrFail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, code)
}

func (h *WetrakrHandlers) check(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	if !h.gate(w, r, wt) {
		return
	}
	state, err := wt.CheckSignIn(r.Context(), h.Actor(r).ID)
	if err != nil {
		wetrakrFail(w, err)
		return
	}
	v, err := h.view(r.Context(), r, wt)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"state": state, "status": v})
}

func (h *WetrakrHandlers) putMine(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	var body struct {
		Movies bool `json:"movies"`
		Shows  bool `json:"shows"`
		Add    bool `json:"add"`
	}
	if !webserver.Decode(w, r, &body, `send {"movies": true, "shows": false, "add": true}`) {
		return
	}
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use WeTrakr here")
		return
	}
	uid := h.Actor(r).ID
	on := body.Movies || body.Shows || body.Add
	if on {
		if !h.gate(w, r, wt) {
			return
		}
		p, err := readWetrakrPerson(r.Context(), h.Store.Read(), uid)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		if p.secret == 0 {
			webserver.Fail(w, http.StatusConflict, "sign in with WeTrakr first")
			return
		}
	}
	if err := wtExec(r.Context(), h.Store, wtSwitchesSQL, uid, body.Movies, body.Shows, body.Add); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if body.Movies || body.Shows {
		h.queue(r, uid)
	}
	h.getMine(w, r, wt)
}

// end signs the person out of WeTrakr. Requests already made stay.
func (h *WetrakrHandlers) end(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	if !mayUseTrakt(r) {
		webserver.Fail(w, http.StatusForbidden, "your account may not use WeTrakr here")
		return
	}
	if err := wt.SignOut(r.Context(), h.Actor(r).ID); err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	h.getMine(w, r, wt)
}

// syncNow reads the person's watchlist now instead of at the next pass.
func (h *WetrakrHandlers) syncNow(w http.ResponseWriter, r *http.Request, wt *Wetrakr) {
	if !h.gate(w, r, wt) {
		return
	}
	id, ok := h.queue(r, h.Actor(r).ID)
	if !ok {
		webserver.Fail(w, http.StatusServiceUnavailable, "could not start the check; try again")
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": id})
}

func (h *WetrakrHandlers) queue(r *http.Request, uid int64) (int64, bool) {
	if h.Queue == nil {
		return 0, false
	}
	id, _, err := h.Queue.EnqueueAt(r.Context(), KindWetrakr, nil, map[string]any{"user_id": uid},
		"wetrakr:"+strconv.FormatInt(uid, 10), domain.Actor{Kind: "user", ID: uid}, time.Time{})
	return id, err == nil
}
