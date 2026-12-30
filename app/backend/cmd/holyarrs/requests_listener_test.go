package main

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// The requests address serves the app under the same base, without first-run
// setup, and closes with the app.
func TestRequestsAddressServes(t *testing.T) {
	c, err := parseFlags([]string{"-config", t.TempDir(), "-url-base", "/tv", "-requests-addr", freeAddr(t)}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _, stop := runApp(t, c)
	get := func(method, url string) int {
		t.Helper()
		req, _ := http.NewRequest(method, "http://"+url, strings.NewReader("{}"))
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	for _, x := range []struct {
		method, path   string
		main, requests int
	}{
		{"GET", "/tv/api/v1/auth/state", 200, 200},
		{"GET", "/tv/api/v1/home", 401, 401},
		{"POST", "/tv/api/v1/auth/setup", 400, 404},
		{"POST", "/tv/mcp", 401, 404},
		{"GET", "/api/v1/auth/state", 404, 404},
	} {
		if got := get(x.method, addr+x.path); got != x.main {
			t.Errorf("main address %s %s: %d, want %d", x.method, x.path, got, x.main)
		}
		if got := get(x.method, c.RequestsAddr+x.path); got != x.requests {
			t.Errorf("requests address %s %s: %d, want %d", x.method, x.path, got, x.requests)
		}
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.Dial("tcp", c.RequestsAddr); err == nil {
		conn.Close()
		t.Error("the requests address is still open after the stop")
	}
}

// An address that is taken leaves the main address working.
func TestRequestsAddressTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := parseFlags([]string{"-config", t.TempDir(), "-requests-addr", ln.Addr().String()}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _, _ := runApp(t, c)
	resp, err := http.Get("http://" + addr + "/readyz")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("main address: %v %v", resp, err)
	}
	resp.Body.Close()
}

func TestRequestsAddressValue(t *testing.T) {
	for v, ok := range map[string]bool{":6263": true, "127.0.0.1:6263": true, "[::1]:6263": true, " :6263 ": true, "": true, " ": true, "6263": false, ":http": false, "x": false} {
		t.Setenv(EnvRequestsAddr, v)
		var out strings.Builder
		if _, err := parseFlags(nil, &out); (err == nil) != ok || !ok && !strings.Contains(out.String(), EnvRequestsAddr) {
			t.Errorf("%q: %v %q", v, err, out.String())
		}
	}
}
