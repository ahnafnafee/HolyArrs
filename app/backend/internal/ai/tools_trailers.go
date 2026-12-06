package ai

import (
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// toolTrailers is playable trailer links for a batch of titles, from what
// the trailer pass kept. A title without a kept stream is left out of the
// batch answer (the route noted it for the next pass), so its entry says
// so instead of starting a lookup.
func toolTrailers(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	raw, ok := args["titles"].([]any)
	if !ok || len(raw) == 0 || len(raw) > 40 {
		return nil, failure{"send titles as a list of 1 to 40 titles"}
	}
	var ids []string
	seen := map[string]bool{}
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, failure{"each title needs a kind and a tmdb_id"}
		}
		kind := str(m, "kind")
		id := str(m, "tmdb_id")
		if (kind != "movie" && kind != "show") || id == "" || len(id) > 12 || strings.Trim(id, "0123456789") != "" {
			return nil, failure{"send each title as a kind (movie or show) and a tmdb_id of digits, like 693134"}
		}
		k := kind + ":" + id
		if !seen[k] {
			seen[k] = true
			ids = append(ids, k)
		}
	}
	v, err := h.read(r, who, "/api/v1/trailer/batch?ids="+strings.Join(ids, ","))
	out, ok := v.(map[string]any)
	if err != nil || !ok {
		return v, err
	}
	streams, _ := out["streams"].(map[string]any)
	entries := make([]any, 0, len(ids))
	for _, k := range ids {
		kind, id, _ := strings.Cut(k, ":")
		entry := map[string]any{"kind": kind, "tmdb_id": id}
		if s, ok := streams[k].(map[string]any); ok {
			entry["found"] = true
			for _, f := range []string{"type", "url", "mp4_url", "mp4_audio", "width", "height", "audio", "key", "proxy_url", "duration", "peak", "expires_at"} {
				if s[f] != nil {
					entry[f] = s[f]
				}
			}
			// The relay address is a path the app cannot reach; give the
			// full link, at the address the app itself used.
			if p, _ := s["proxy_url"].(string); p != "" {
				scheme := "http"
				if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
					scheme = "https"
				}
				entry["proxy_url"] = scheme + "://" + r.Host + p
			}
		} else {
			entry["found"] = false
			entry["error"] = "no trailer kept yet; it is noted for the next trailer pass"
		}
		entries = append(entries, entry)
	}
	return map[string]any{"trailers": entries}, nil
}
