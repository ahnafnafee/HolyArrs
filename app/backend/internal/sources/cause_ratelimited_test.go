package sources

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
)

// A Source on https that answers 429 is slowed, not an http/https mix-up
// (#1201): the second look at the address must not run. A Go TLS server
// answers a plain request on its port with "HTTP/1.0 400", which the second
// look reads as "speaks http".
func TestCauseAtRateLimitedKeepsScheme(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	err := &Error{Kind: KindRateLimited, Msg: "the Source asked us to slow down"}
	if got := CauseAt(err, srv.URL, dial); got != doctor.Unknown {
		t.Fatalf("cause = %q, want none", got)
	}
}

// The Source test line for a 429 names the Source's own reason and the wait
// it asked for, through the real client, like Prowlarr's answer in #1201.
func TestSlowDownLine(t *testing.T) {
	prowlarr := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<error code="429" description="Indexer is disabled till 12/01/2026 02:57:44 due to recent failures." />`
	cases := []struct {
		name, retry, body, want string
	}{
		{"reporter's answer", "1752", prowlarr,
			"The Source asked HolyArrs to slow down: Indexer is disabled till 12/01/2026 02:57:44 due to recent failures. Try again in 30 min."},
		{"bare 429", "", "", "The Source asked HolyArrs to slow down. Try again later."},
		{"wait only", "90", "Too Many Requests", "The Source asked HolyArrs to slow down. Try again in 2 min."},
		{"reason only", "", `<error code="429" description="Request limit reached"/>`,
			"The Source asked HolyArrs to slow down: Request limit reached. Try again later."},
		{"odd header", "soon", prowlarr,
			"The Source asked HolyArrs to slow down: Indexer is disabled till 12/01/2026 02:57:44 due to recent failures. Try again later."},
		{"zero header", "0", "", "The Source asked HolyArrs to slow down. Try again later."},
		{"date header", time.Now().Add(10 * time.Minute).UTC().Format(http.TimeFormat), "",
			"The Source asked HolyArrs to slow down. Try again in 10 min."},
		{"past date", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), "", "The Source asked HolyArrs to slow down. Try again later."},
		{"huge wait capped", "99999999", "", "The Source asked HolyArrs to slow down. Try again in 1440 min."},
		{"html page", "", "<html><body>slow down</body></html>", "The Source asked HolyArrs to slow down. Try again later."},
		{"hostile reason", "", `<error code="429" description="a&#10;b&#9;c ` + strings.Repeat("x", 300) + `"/>`,
			"The Source asked HolyArrs to slow down: a b c " + strings.Repeat("x", 154) + "…. Try again later."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.retry != "" {
					w.Header().Set("Retry-After", tc.retry)
				}
				w.Header().Set("Content-Type", "application/rss+xml")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, err := New(Config{URL: srv.URL, AllowLocal: true}).Test(ctx)
			if err == nil {
				t.Fatal("want an error")
			}
			if got := Explain(err); got != tc.want {
				t.Errorf("text\n got %q\nwant %q", got, tc.want)
			}
			if got := CauseOf(err); got != doctor.Unknown {
				t.Errorf("cause = %q, want none", got)
			}
		})
	}
}
