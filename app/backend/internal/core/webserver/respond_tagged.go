package webserver

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// TagFor hashes parts into a quoted ETag. Length-prefixing prevents boundary
// collisions between adjacent parts.
func TagFor(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(strconv.Itoa(len(p))))
		_, _ = h.Write([]byte{':'})
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{'\n'})
	}
	sum := h.Sum(nil)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

func tagMatches(inm, tag string) bool {
	if inm == "" || tag == "" {
		return false
	}
	for _, t := range strings.Split(inm, ",") {
		if t = strings.TrimSpace(t); t == tag || t == "*" || strings.TrimPrefix(t, "W/") == tag {
			return true
		}
	}
	return false
}

// NotModified writes ETag, default Cache-Control, and 304 Not Modified when
// If-None-Match matches tag so callers can skip building expensive responses.
// When it returns false it leaves headers untouched so error paths do not emit
// a bogus ETag.
func NotModified(w http.ResponseWriter, r *http.Request, tag string) bool {
	if !tagMatches(r.Header.Get("If-None-Match"), tag) {
		return false
	}
	h := w.Header()
	h.Set("ETag", tag)
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "private, no-cache")
	}
	w.WriteHeader(http.StatusNotModified)
	return true
}

// seen maps a request's inputs (a TagFor of the data revision, the viewer
// and the query) to the ETag of the body last built from them.
var seen = struct {
	sync.Mutex
	tags map[string]string
}{tags: map[string]string{}}

// seenMax bounds seen; past it the map starts over.
const seenMax = 1024

// Unchanged answers 304 without building the reply when the browser already
// holds the body built from the same key.
func Unchanged(w http.ResponseWriter, r *http.Request, key string) bool {
	seen.Lock()
	tag := seen.tags[key]
	seen.Unlock()
	return NotModified(w, r, tag)
}

// WriteKeyedJSON is WriteTaggedJSON that remembers the body's ETag under key.
// The ETag stays a hash of the body, so an unchanged reply is still a 304
// after the key moves on (a new minute, or a write elsewhere).
func WriteKeyedJSON(w http.ResponseWriter, r *http.Request, key string, v any) {
	tag := WriteTaggedJSON(w, r, v)
	if key == "" || tag == "" {
		return
	}
	seen.Lock()
	defer seen.Unlock()
	if len(seen.tags) >= seenMax {
		clear(seen.tags)
	}
	seen.tags[key] = tag
}

// WriteTaggedJSON writes v with an ETag (a hash of the body) and, unless
// the handler set its own, "private, no-cache", so the browser keeps the
// answer and revalidates it; a matching If-None-Match gets 304.
func WriteTaggedJSON(w http.ResponseWriter, r *http.Request, v any) string {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		Internal(w, "webserver", err)
		return ""
	}
	sum := sha256.Sum256(buf.Bytes())
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	if NotModified(w, r, tag) {
		return tag
	}
	h := w.Header()
	h.Set("ETag", tag)
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "private, no-cache")
	}
	h.Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return tag
}
