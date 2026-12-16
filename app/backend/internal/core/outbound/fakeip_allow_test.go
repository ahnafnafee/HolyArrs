package outbound

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

// proxyStandIn turns on an app proxy that stands in for the network: the
// channel gets the address the policy let through.
func proxyStandIn(t *testing.T) <-chan string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan string, 16)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if r, err := http.ReadRequest(bufio.NewReader(c)); err == nil {
					got <- r.Host
					_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
					_, _ = io.Copy(io.Discard, c) // until the caller hangs up
				}
			}()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	p, err := ParseProxy(ProxySettings{Type: "http", Host: "127.0.0.1", Port: port})
	if err != nil {
		t.Fatal(err)
	}
	SetProxy(p)
	t.Cleanup(func() { SetProxy(nil) })
	return got
}

// A name that resolves into the fake range.
func TestBuiltinDialerAllowsFakeIPForBuiltinHostsOnly(t *testing.T) {
	got := proxyStandIn(t)
	old := lookup
	defer func() { lookup = old }()
	answer := "198.18.0.5"
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP(answer)}, nil }

	dial := func(addr string) error {
		c, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", addr)
		if err == nil {
			c.Close()
		}
		return err
	}
	refused := func(addr string) {
		t.Helper()
		if err := dial(addr); !errors.Is(err, ErrAddressRefused) {
			t.Errorf("%s: got %v, want refused", addr, err)
		}
	}

	t.Setenv(EnvAllowFakeIP, "")
	refused("image.tmdb.org:443")

	t.Setenv(EnvAllowFakeIP, "1")
	for _, addr := range []string{"image.tmdb.org:443", "API.themoviedb.org:443", "api.holyarrs.com:443"} {
		if err := dial(addr); err != nil {
			t.Errorf("%s: %v", addr, err)
		} else if to := <-got; to != "198.18.0.5:443" {
			t.Errorf("%s went to %s", addr, to)
		}
	}
	for _, addr := range []string{"evil.example:443", "image.tmdb.org.evil.example:443", "x.image.tmdb.org:443", "image.tmdb.org:80", "image.tmdb.org:8080", "198.18.0.5:443"} {
		refused(addr)
	}
	// The exception is only the fake range, never another refused address.
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "100.64.0.1", "169.254.169.254", "64:ff9b::c612:5"} {
		answer = ip
		refused("image.tmdb.org:443")
	}
}

// The warning names HOLYARRS_ALLOW_FAKEIP only where turning it on helps: a
// built-in host while it is off.
func TestFakeIPMessageNamesTheSettingOnlyWhenItHelps(t *testing.T) {
	const hint = "HOLYARRS_ALLOW_FAKEIP=1"
	for _, c := range []struct {
		env, host string
		want      bool
	}{
		{"", "image.tmdb.org", true},
		{"", "IMAGE.TMDB.ORG", true},
		{"0", "api.holyarrs.com", true},
		{"", "musicbrainz.example.net", false},
		{"1", "image.tmdb.org", false},
		{"on", "api.holyarrs.com", false},
	} {
		t.Setenv(EnvAllowFakeIP, c.env)
		if got := strings.Contains(FakeIPMessage(c.host), hint); got != c.want {
			t.Errorf("env %q host %q: names the setting = %v, want %v", c.env, c.host, got, c.want)
		}
	}
}
