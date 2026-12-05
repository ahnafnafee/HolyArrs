package metadata

import (
	"context"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Down is the plain-words notice shown while the metadata server is not
// answering.
const Down = "Metadata server is down, searches and new artwork will return when it's back"

// Slow is the notice for a server that answers, but not in time.
const Slow = "The metadata server is slow right now. This comes back on its own."

// Handlers serves the metadata routes that need no other module.
type Handlers struct {
	// Up reports whether the metadata server answers; nil counts as up.
	Up func(context.Context) bool
	// FakeIP is the host last refused for a fake address, "" when none.
	FakeIP func() string
	// OwnTMDB says TMDB lookups still work with the owner's own TMDB key
	// while the server is down; nil is false.
	OwnTMDB func(context.Context) bool
}

// Routes registers the metadata routes.
func (h *Handlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/metadata/health", h.health)
}

// health answers whether the metadata server is up, and while it is down
// whether TMDB lookups go on with the owner's own TMDB key (tmdb_own_key).
// The check is cheap and cached for about a minute.
func (h *Handlers) health(w http.ResponseWriter, r *http.Request) {
	up := h.Up == nil || h.Up(r.Context())
	body := map[string]any{"up": up}
	if !up {
		body["message"] = Down
		if h.OwnTMDB != nil && h.OwnTMDB(r.Context()) {
			body["tmdb_own_key"] = true
		}
		if h := h.fakeIP(); h != "" {
			body["fakeIP"], body["message"] = h, outbound.FakeIPMessage(h)
		}
	}
	webserver.WriteJSON(w, http.StatusOK, body)
}

func (h *Handlers) fakeIP() string {
	if h.FakeIP == nil {
		return ""
	}
	return h.FakeIP()
}
