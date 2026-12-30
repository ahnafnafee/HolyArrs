package updates

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// InstallView is what Settings and Status show about in-app updates.
type InstallView struct {
	// Available says this build can install updates itself (keys pinned,
	// not a packaged build, Linux).
	Available bool   `json:"available"`
	Mode      string `json:"mode"`
	// ModeLocked says HOLYARRS_UPDATES sets the mode.
	ModeLocked bool `json:"mode_locked"`
	// CheckOn says HolyArrs asks about new versions at all ("Tell me about
	// new versions"); off means no update request and no installs.
	CheckOn bool `json:"check_on"`
	// Offline is HOLYARRS_OFFLINE=on: no update request, whatever CheckOn
	// was set to.
	Offline bool `json:"offline,omitempty"`
	// Source is "image" or "update": where the running program came from.
	Source string `json:"source"`
	// Previous is the version "Go back" returns to ("" when none).
	Previous string       `json:"previous,omitempty"`
	Launch   LaunchStatus `json:"launch"`
	Progress Progress     `json:"progress"`
	// Ready is the downloaded, checked version waiting for "Update now".
	Ready  string `json:"ready,omitempty"`
	OneWay bool   `json:"one_way,omitempty"`
	// Skipped says this install went back from the newest version, which then
	// installs only when a person asks for it: "chosen" when somebody pressed
	// Go back, "failed" when it did not start.
	Skipped string `json:"skipped,omitempty"`
	// Installing says an update or going back runs now, not only a download.
	Installing bool   `json:"installing,omitempty"`
	Running    string `json:"running"`
}

// installRoutes adds the in-app update routes.
func (h *Handlers) installRoutes(m *http.ServeMux) {
	h.opened = time.Now()
	m.HandleFunc("GET /api/v1/app/update/install", h.installGet)
	m.HandleFunc("POST /api/v1/app/update/install", h.installNow)
	m.HandleFunc("POST /api/v1/app/update/go-back", h.goBack)
	m.HandleFunc("PUT /api/v1/app/update/mode", h.setMode)
}

// View is the in-app update state.
func (h *Handlers) View(ctx context.Context) InstallView {
	c := h.Checker
	mode, locked := c.Mode(ctx)
	v := InstallView{Available: c.CanInstall(), Mode: mode, ModeLocked: locked, CheckOn: c.updateOn(ctx), Offline: outbound.Offline(), Source: "image", Running: c.Version, Progress: Progress{Phase: PhaseIdle}}
	if in := c.Installer; in != nil {
		v.Launch = in.Launch()
		v.Progress, v.Installing = in.Progress(), in.Installing()
		v.Previous = in.Previous(h.ImageVersion)
		if v.Previous != "" {
			v.Source = "update"
		}
		v.Skipped = in.skipped(c.Update(ctx).Latest)
		if ch, ok := in.Staged(); ok {
			v.Ready, v.OneWay = ch.Version, ch.OneWay
		}
	}
	return v
}

// oldPageWait is how long after a start on a downloaded version a page from
// before 1.4.16 is told that the restart still goes on.
const oldPageWait = 15 * time.Second

func (h *Handlers) installGet(w http.ResponseWriter, r *http.Request) {
	v := h.View(r.Context())
	// Pages up to 1.4.15 lose sight of an update they started, and would go on
	// offering the version that runs already. Told once more that it restarts,
	// they look again and reload. Newer pages say page=1 and hear the truth.
	if r.URL.Query().Get("page") == "" && v.Source == "update" && v.Progress.Phase == PhaseIdle && time.Since(h.opened) < oldPageWait {
		v.Running, v.Progress = v.Previous, Progress{Phase: PhaseRestarting, Version: v.Running}
	}
	webserver.WriteJSON(w, http.StatusOK, v)
}

// installNow updates now, downloading the new version first when needed; that
// and waiting for idle can take minutes, so it runs on and the page follows
// the progress.
func (h *Handlers) installNow(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OneWay bool `json:"one_way"`
	}
	if !webserver.DecodeOptional(w, r, &body, `send nothing, or {"one_way": true} to agree to a version nobody can go back from`) {
		return
	}
	if err := h.Checker.UpdateNow(r.Context(), body.OneWay); err != nil {
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "one_way": errors.Is(err, errOneWay)})
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, h.View(r.Context()))
}

// goBack returns to the previous version. When that version cannot read the
// data any more, the data from before the update goes back too: the answer is
// then 409 with that data's time until the owner agrees to it.
func (h *Handlers) goBack(w http.ResponseWriter, r *http.Request) {
	in := h.Checker.Installer
	if in == nil {
		webserver.Fail(w, http.StatusConflict, "In-app updates are not available in this build.")
		return
	}
	var body struct {
		Data bool `json:"data"`
	}
	if !webserver.DecodeOptional(w, r, &body, `send nothing, or {"data": true} to put back the data from before the update too`) {
		return
	}
	old, err := in.BackNeeds(r.Context())
	if err != nil {
		webserver.Fail(w, http.StatusConflict, err.Error())
		return
	}
	if old != nil {
		if !mayPutBack(w, r) {
			return
		}
		if !body.Data {
			webserver.WriteJSON(w, http.StatusConflict, map[string]any{"data_from": old.At,
				"error": `the update changed how the data is stored, so the data from before it has to go back too; send {"data": true} to agree`})
			return
		}
		if who, ok := webserver.From(r.Context()); ok && who.Via == "session" && !accounts.RecentLocal(r) {
			webserver.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "confirm your local password again before using this route", "code": "reauth"})
			return
		}
	}
	if err := in.GoBack(r.Context(), old); err != nil {
		webserver.Fail(w, http.StatusConflict, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, h.View(r.Context()))
}

// mayPutBack says the caller may put older data in place, as for restoring a
// backup: the owner, signed in. Otherwise it has answered. As there, a browser
// session confirms its password too, once the owner has said yes.
func mayPutBack(w http.ResponseWriter, r *http.Request) bool {
	if who, ok := webserver.From(r.Context()); ok && who.Role != webserver.RoleOwner {
		webserver.Fail(w, http.StatusForbidden, "only the owner can put back the data from before the update")
		return false
	}
	return webserver.RequireStrong(w, r)
}

func (h *Handlers) setMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode    string `json:"mode"`
		CheckOn *bool  `json:"check_on"`
	}
	if !webserver.Decode(w, r, &body, "the update mode is off, ask or auto") {
		return
	}
	if body.CheckOn != nil {
		if err := h.Checker.SetCheckOn(r.Context(), *body.CheckOn); err != nil {
			webserver.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if body.Mode == "" {
			webserver.WriteJSON(w, http.StatusOK, h.View(r.Context()))
			return
		}
	}
	if err := h.Checker.SetMode(r.Context(), body.Mode); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, ErrModeLocked) {
			code = http.StatusConflict
		}
		webserver.Fail(w, code, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusOK, h.View(r.Context()))
}
