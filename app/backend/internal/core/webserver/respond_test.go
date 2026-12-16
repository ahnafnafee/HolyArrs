package webserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// DecodeOptional takes an empty body for no body however it arrives: with
// Content-Length: 0, or with no length (ContentLength -1), as a proxy may pass
// on a bodiless POST chunked. A body that is there is read as Decode reads it.
func TestDecodeOptional(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		length int64 // the request's ContentLength; -1 is unknown, as for a chunked body
		code   int   // 0: decoded, nothing answered
		kind   string
	}{
		{"no body, Content-Length 0", "", 0, 0, ""},
		{"empty body, no length", "", -1, 0, ""},
		{"only spaces, no length", " \r\n", -1, 0, ""},
		{"empty object, no length", "{}", -1, 0, ""},
		{"a field, no length", `{"kind":"movie"}`, -1, 0, "movie"},
		{"a field, with its length", `{"kind":"show"}`, 15, 0, "show"},
		{"broken JSON", `{"kind":`, -1, http.StatusBadRequest, ""},
		{"not JSON", "kind=movie", -1, http.StatusBadRequest, ""},
		{"over the limit", `{"kind":"` + strings.Repeat("a", maxJSONBody) + `"}`, -1, http.StatusRequestEntityTooLarge, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/x", strings.NewReader(c.body))
			r.ContentLength = c.length
			rec := httptest.NewRecorder()
			var in struct {
				Kind string `json:"kind"`
			}
			ok := DecodeOptional(rec, r, &in, "send {kind}")
			if ok != (c.code == 0) {
				t.Fatalf("ok = %v, answered %d %s", ok, rec.Code, rec.Body)
			}
			if c.code != 0 && rec.Code != c.code {
				t.Fatalf("answered %d %s, want %d", rec.Code, rec.Body, c.code)
			}
			if in.Kind != c.kind {
				t.Fatalf("kind %q, want %q", in.Kind, c.kind)
			}
		})
	}
}

// Decode still asks for a body: an empty one is refused with its help.
func TestDecodeRefusesEmptyBody(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/v1/x", strings.NewReader(""))
	r.ContentLength = -1
	rec := httptest.NewRecorder()
	var in struct{}
	if Decode(rec, r, &in, "send {kind}") || rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "send {kind}") {
		t.Fatalf("empty body: answered %d %s, want 400 with help", rec.Code, rec.Body)
	}
}
