package accounts

import (
	"crypto/tls"
	"testing"
)

// #1350: a proxy that always says https must not make the session cookie
// Secure for a browser whose page is plain http, or the browser drops it and
// every sign-in lands back on the sign-in page.
func TestBehindHTTPSFollowsBrowserPage(t *testing.T) {
	cases := []struct {
		name    string
		trusted bool
		proto   string
		origin  string
		tls     bool
		want    bool
	}{
		{"trusted proxy https, https page", true, "https", "https://holyarrs.example", false, true},
		{"trusted proxy https, no Origin (GET)", true, "https", "", false, true},
		{"trusted proxy https, http page", true, "https", "http://holyarrs.example", false, false},
		{"trusted proxy https, HTTP page upper case", true, "https", "HTTP://holyarrs.example", false, false},
		{"trusted proxy https, opaque origin", true, "https", "null", false, true},
		{"untrusted proxy https", false, "https", "https://holyarrs.example", false, false},
		{"trusted proxy http", true, "http", "https://holyarrs.example", false, false},
		{"direct TLS, odd Origin", false, "", "http://x", true, true},
		{"no proxy, plain", false, "", "", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := originGuardAuth(t, c.trusted)
			r := originRequest("/api/v1/auth/login", c.origin)
			if c.proto != "" {
				r.Header.Set("X-Forwarded-Proto", c.proto)
			}
			if c.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if got := a.behindHTTPS(r); got != c.want {
				t.Fatalf("behindHTTPS = %v, want %v", got, c.want)
			}
		})
	}
}
