package ai

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// approvePage is the web page where a person approves an AI app's action.
const approvePage = "/ai/approve"

// approveURL is the link an AI app gives the person, at the address the
// app itself used.
func approveURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + webserver.URLBaseFrom(r.Context()) + approvePage
}

// keyName is what the approve page calls the app: the name the person gave
// its key, since the app's own name is whatever it sends.
func keyName(who webserver.Caller, sent string) string {
	if who.KeyLabel != "" {
		return clean(who.KeyLabel, 60)
	}
	return sent
}

// dropExpired forgets tokens past their time. The caller holds h.mu.
func (h *Handlers) dropExpired(now time.Time) {
	if h.tokens == nil {
		h.tokens = map[string]token{}
	}
	for k, t := range h.tokens {
		if now.After(t.until) {
			delete(h.tokens, k)
		}
	}
}

// approvedFor says whether tok is an approved action of who's key; only
// those count against the action limit, so asking whether it is approved
// yet costs nothing.
func (h *Handlers) approvedFor(who webserver.Caller, tok string) bool {
	if tok == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.tokens[tok]
	return ok && t.approved && t.user == who.UserID && t.key == who.KeyID && !h.clock().After(t.until)
}

// browserOnly is the gate on approving: a browser sign-in of the person,
// never a key (an AI key holds the token it would approve) and never the
// local network without a sign-in.
func browserOnly(w http.ResponseWriter, r *http.Request) (webserver.Caller, bool) {
	who, ok := webserver.From(r.Context())
	if !ok || who.Via != "session" || who.UserID == 0 {
		webserver.FailNoStore(w, http.StatusForbidden, "approve AI actions from your browser, signed in to HolyArrs")
		return who, false
	}
	return who, true
}

// listApprovals is the person's own AI actions waiting for them, newest first.
func (h *Handlers) listApprovals(w http.ResponseWriter, r *http.Request) {
	who, ok := browserOnly(w, r)
	if !ok {
		return
	}
	now := h.clock()
	h.mu.Lock()
	h.dropExpired(now)
	out := []map[string]any{}
	for tok, t := range h.tokens {
		if t.user != who.UserID {
			continue
		}
		item := map[string]any{"token": tok, "tool": t.tool, "client": t.client, "approved": t.approved,
			"expires_in_s": int(t.until.Sub(now).Seconds()), "made": t.made.UTC().Format(time.RFC3339)}
		for _, k := range []string{"tmdb_id", "kind", "name", "year", "choice", "library_folder", "plugin_tool", "args"} {
			if v, has := t.shown[k]; has {
				item[k] = v
			}
		}
		out = append(out, item)
	}
	h.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i]["made"].(string) > out[j]["made"].(string) })
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"enabled": h.on(r.Context()), "approvals": out})
}

// decideApproval approves or denies one waiting action. Approving gives the
// AI app a fresh window to make its second call; denying forgets the token.
func (h *Handlers) decideApproval(w http.ResponseWriter, r *http.Request) {
	who, ok := browserOnly(w, r)
	if !ok {
		return
	}
	if !h.on(r.Context()) {
		webserver.FailNoStore(w, http.StatusForbidden, "AI connections are off")
		return
	}
	var in struct {
		Allow *bool `json:"allow"`
	}
	if !webserver.Decode(w, r, &in, `send {"allow": true} or {"allow": false}`) {
		return
	}
	if in.Allow == nil {
		webserver.Fail(w, http.StatusBadRequest, `send {"allow": true} or {"allow": false}`)
		return
	}
	tok := r.PathValue("token")
	now := h.clock()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropExpired(now)
	t, found := h.tokens[tok]
	if !found || t.user != who.UserID {
		webserver.FailNoStore(w, http.StatusNotFound, "this AI action is not waiting any more; it was used, denied or timed out")
		return
	}
	if !*in.Allow {
		delete(h.tokens, tok)
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"approved": false})
		return
	}
	t.approved = true
	t.until = now.Add(confirmFor)
	h.tokens[tok] = t
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"approved": true, "expires_in_s": int(confirmFor.Seconds())})
}
