package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// SABnzbd refuses a bad NZB with no reason in its answer; the reason is only in
// its warnings, so the error carries that line.
func TestSabnzbdRefusalSaysWhy(t *testing.T) {
	const name = "Film & Co 2026 1080p"
	why := "not well-formed (invalid token): line 16, column 18"
	for _, tc := range []struct{ label, warnings, want string }{
		{"warning for this file", `{"warnings":[{"type":"WARNING","text":"Invalid NZB file Film &amp; Co 2026 1080p.nzb, skipping (error: ` + why + `)\nmore","time":2},{"type":"WARNING","text":"Invalid NZB file Other.nzb, skipping (error: other)","time":3}]}`,
			"sabnzbd said no: Invalid NZB file Film & Co 2026 1080p.nzb, skipping (error: " + why + ")"},
		{"plain text warnings", `{"warnings":["WARNING Invalid NZB file Film & Co 2026 1080p.nzb"]}`, "sabnzbd said no"},
		{"nothing about this file", `{"warnings":[{"text":"Disk nearly full"}]}`, "sabnzbd said no"},
		{"no warnings list", `{"status":false,"error":"not implemented"}`, "sabnzbd said no"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("mode") {
			case "addfile":
				_, _ = io.WriteString(w, `{"status":false,"nzo_ids":[]}`)
			case "warnings":
				_, _ = io.WriteString(w, tc.warnings)
			default:
				_, _ = io.WriteString(w, `{"queue":{"slots":[]},"history":{"slots":[]}}`)
			}
		}))
		_, err := NewSabnzbd(srv.URL, "k", srv.Client()).Add(context.Background(), AddRequest{Name: name, File: []byte("<nzb/>")})
		srv.Close()
		if err == nil || err.Error() != tc.want || !strings.HasPrefix(err.Error(), "sabnzbd said no") {
			t.Errorf("%s: got %v, want %q", tc.label, err, tc.want)
		}
	}
}
