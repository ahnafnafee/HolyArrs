package mediaservers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// guardPlayback refuses a change to monitoring from anyone but the owner. A
// value equal to the saved one (a config file, a settings form) is dropped, so
// the write keeps whatever is saved by then.
func (h *Handlers) guardPlayback(w http.ResponseWriter, r *http.Request, id int64, in *Input) bool {
	if in.MonitorPlayback == nil || playbackOwner(r) {
		return true
	}
	if old, err := getServer(r.Context(), h.Store.Read(), id); err == nil && old.MonitorPlayback == *in.MonitorPlayback {
		in.MonitorPlayback = nil
		return true
	}
	return requirePlaybackOwner(w, r)
}

func playbackOwner(r *http.Request) bool {
	c, ok := webserver.From(r.Context())
	return ok && c.Role == webserver.RoleOwner && c.Via == "session"
}

// playbackViewer is the owner or an admin signed in at a browser. Admins may
// watch what is playing; changing or clearing it stays with the owner.
func playbackViewer(r *http.Request) bool {
	c, ok := webserver.From(r.Context())
	return ok && (c.Role == webserver.RoleOwner || c.Role == webserver.RoleAdmin) && c.Via == "session"
}

func requirePlaybackViewer(w http.ResponseWriter, r *http.Request) bool {
	if playbackViewer(r) {
		return true
	}
	webserver.Fail(w, http.StatusForbidden, "sign in as the owner or an admin to see playback")
	return false
}

// playbackSources lists the connections whose playback is on, for the
// owner and admins (the full list needs the Settings permission).
func (h *Handlers) playbackSources(w http.ResponseWriter, r *http.Request) {
	if !requirePlaybackViewer(w, r) {
		return
	}
	ms, err := listServers(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	type source struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	out := []source{}
	for _, m := range ms {
		if monitorsPlayback(m.Kind) && m.MonitorPlayback {
			out = append(out, source{ID: m.ID, Name: m.Name, Kind: m.Kind})
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"media_servers": out})
}

func requirePlaybackOwner(w http.ResponseWriter, r *http.Request) bool {
	if playbackOwner(r) {
		return true
	}
	webserver.Fail(w, http.StatusForbidden, "sign in as the owner to manage playback")
	return false
}

func (h *Handlers) playbackServer(w http.ResponseWriter, r *http.Request) (domain.MediaServer, bool) {
	if !requirePlaybackOwner(w, r) {
		return domain.MediaServer{}, false
	}
	return h.playbackServerFor(w, r)
}

// playbackServerViewed is playbackServer for reads, which admins may make.
func (h *Handlers) playbackServerViewed(w http.ResponseWriter, r *http.Request) (domain.MediaServer, bool) {
	if !requirePlaybackViewer(w, r) {
		return domain.MediaServer{}, false
	}
	return h.playbackServerFor(w, r)
}

func (h *Handlers) playbackServerFor(w http.ResponseWriter, r *http.Request) (domain.MediaServer, bool) {
	id, ok := idParam(w, r)
	if !ok {
		return domain.MediaServer{}, false
	}
	m, err := getServer(r.Context(), h.Store.Read(), id)
	if err != nil {
		writeError(w, err)
		return m, false
	}
	if !monitorsPlayback(m.Kind) {
		webserver.Fail(w, http.StatusNotFound, "no such media server")
		return m, false
	}
	return m, true
}

// setPlaybackMonitoring turns collection on or off for a connection.
func (h *Handlers) setPlaybackMonitoring(w http.ResponseWriter, r *http.Request) {
	m, ok := h.playbackServer(w, r)
	if !ok {
		return
	}
	var in watchSetting
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Enabled == nil {
		webserver.Fail(w, http.StatusBadRequest, `send {"enabled": true} or {"enabled": false}`)
		return
	}
	ctx := r.Context()
	err := h.Store.Write(ctx, func(tx *sql.Tx) error {
		current, err := getServer(ctx, tx, m.ID)
		if err != nil || current.MonitorPlayback == *in.Enabled {
			return err
		}
		current.MonitorPlayback = *in.Enabled
		if err := updateServer(tx, &current, actorOf(r)); err != nil {
			return err
		}
		return resetPlayback(ctx, tx, m.ID, false)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, in)
}

// playback returns the owner view of a connection, with the latest
// active streams and a page of stopped plays matching the history filters.
// The id "all" reads every server together.
func (h *Handlers) playback(w http.ResponseWriter, r *http.Request) {
	var m domain.MediaServer
	ok := false
	if r.PathValue("id") == "all" {
		ok = requirePlaybackViewer(w, r)
	} else {
		m, ok = h.playbackServerViewed(w, r)
	}
	if !ok {
		return
	}
	query := r.URL.Query()
	offset, err := playbackOffset(query.Get("offset"))
	if err != nil {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	filter := playbackFilter{account: playbackText(query.Get("account"), 160), title: playbackText(query.Get("title"), 500), library: playbackText(query.Get("library"), 160), offset: offset}
	if from := query.Get("from"); from != "" {
		day, err := time.Parse(time.DateOnly, from)
		if err != nil {
			webserver.Fail(w, http.StatusBadRequest, "invalid playback history date range")
			return
		}
		filter.from = database.FormatTime(day)
	}
	if through := query.Get("through"); through != "" {
		day, err := time.Parse(time.DateOnly, through)
		if err != nil {
			webserver.Fail(w, http.StatusBadRequest, "invalid playback history date range")
			return
		}
		filter.until = database.FormatTime(day.AddDate(0, 0, 1))
		if strings.Compare(filter.from, filter.until) >= 0 {
			webserver.Fail(w, http.StatusBadRequest, "invalid playback history date range")
			return
		}
	}
	tx, err := h.Store.Read().BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := readPlayback(r.Context(), tx, m, filter, time.Now())
	if err != nil {
		internalError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// clearPlayback removes recorded plays for the connection. An active
// stream can appear again on the next snapshot if monitoring is still on.
func (h *Handlers) clearPlayback(w http.ResponseWriter, r *http.Request) {
	m, ok := h.playbackServer(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := h.Store.Write(ctx, func(tx *sql.Tx) error {
		return resetPlayback(ctx, tx, m.ID, true)
	}); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
