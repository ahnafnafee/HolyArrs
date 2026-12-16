package accounts

import (
	"net/http"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Visits a forwarding plugin hands in from the public internet (Tailscale
// Funnel, #1604). The plugin lets only the AI connection and the routes an AI
// app calls to sign in through; HolyArrs checks again here, so a plugin bug
// cannot open anything else.
const (
	// PluginFunnelHeader is "1" on a visit from the internet.
	PluginFunnelHeader = "X-Holyarrs-Tailscale-Funnel"
	// PluginProtoHeader is "https" when the visitor reached the plugin over TLS.
	PluginProtoHeader = "X-Holyarrs-Tailscale-Proto"
)

// fromInternet says whether r came through a plugin's public door. Any copy
// of the header counts, marked or not: a forged one only shuts its sender out.
func fromInternet(r *http.Request) bool { return len(r.Header.Values(PluginFunnelHeader)) > 0 }

// internetRoute is all a visit from the internet may reach: the AI
// connection and the routes an AI app calls before it has a key. Allowing an
// app (/oauth/authorize, /login, /ai) is never on it.
func internetRoute(r *http.Request) bool {
	if r.URL.RawPath != "" || r.Header.Get("Upgrade") != "" {
		return false
	}
	if mcpPath(r.URL.Path) {
		return r.Method == http.MethodPost || r.Method == http.MethodGet || r.Method == http.MethodDelete
	}
	return aiPublic(r) && r.URL.Path != "/oauth/authorize"
}

// FunnelWall answers 404 to every visit from the internet outside
// internetRoute, before any other handler sees it.
func FunnelWall(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fromInternet(r) && (!pluginMarked(r) || !internetRoute(r)) {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// internetKeyOK says whether who may use the AI connection from the
// internet: only an AI key (scope mcp), never a full API key.
func internetKeyOK(r *http.Request, who webserver.Caller) bool {
	return !fromInternet(r) || slices.Contains(who.Scopes, webserver.ScopeMCP)
}

// pluginHTTPS says whether r is a marked visit the plugin received over TLS.
func pluginHTTPS(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get(PluginProtoHeader), "https") && pluginMarked(r)
}
