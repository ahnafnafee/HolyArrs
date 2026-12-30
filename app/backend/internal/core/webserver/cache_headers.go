package webserver

import (
	"net/http"
	"strings"
)

// AddVary appends each Vary header token not already present, preserving
// existing tokens such as Accept-Encoding set by Compress middleware.
func AddVary(h http.Header, values ...string) {
	existing := h.Values("Vary")
	seen := make(map[string]bool, len(existing)+len(values))
	for _, line := range existing {
		for _, tok := range strings.Split(line, ",") {
			tok = strings.ToLower(strings.TrimSpace(tok))
			if tok != "" {
				seen[tok] = true
			}
		}
	}
	var add []string
	for _, v := range values {
		for _, tok := range strings.Split(v, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			low := strings.ToLower(tok)
			if !seen[low] {
				seen[low] = true
				add = append(add, tok)
			}
		}
	}
	if len(add) > 0 {
		h.Add("Vary", strings.Join(add, ", "))
	}
}

// CacheHeaders marks an answer that depends on who asks: it varies by
// sign-in and by the language the page is shown in (titles and synopses
// follow it), and a private one (a Kid's) is never reused without asking
// again. Others get cache ("" for none).
func CacheHeaders(w http.ResponseWriter, cache string, private bool) {
	AddVary(w.Header(), "Cookie", "Authorization", "X-HolyArrs-Language", "Accept-Language")
	if private {
		cache = "private, no-cache"
	}
	if cache != "" {
		w.Header().Set("Cache-Control", cache)
	}
}
