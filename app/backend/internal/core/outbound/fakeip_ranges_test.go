package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// Only ranges proxies hand out as fake addresses are taken; a range that
// holds this machine or a home network never is.
func TestFakeIPRanges(t *testing.T) {
	t.Setenv(EnvFakeIPRanges, " 100.64.0.0/10, fdfe:dcba:9876::/64 198.18.0.0/16;fc00::/18,240.0.0.0/4,"+
		"127.0.0.0/8,10.0.0.0/8,192.168.0.0/16,172.16.0.0/12,169.254.0.0/16,0.0.0.0/0,::/0,100.0.0.0/8,fe80::/10,::1/128,::ffff:127.0.0.1/128,28.0.0.0/8,nonsense,100.64.0.1,100.64.0.1/10")
	nets, bad := fakeIPRanges()
	var got []string
	for _, n := range nets {
		got = append(got, n.String())
	}
	if want := []string{"100.64.0.0/10", "fdfe:dcba:9876::/64", "198.18.0.0/16", "fc00::/18", "240.0.0.0/4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("taken %v, want %v", got, want)
	}
	if len(bad) != 15 {
		t.Errorf("refused %d entries: %v", len(bad), bad)
	}
}

// A custom range opens for built-in hosts on 443 only, with the setting on,
// and never for a cloud metadata address inside it. The app proxy path is
// used: it asks only the policy, not the direct dialer's metadata check.
func TestBuiltinDialerCustomFakeRange(t *testing.T) {
	to := proxyStandIn(t)
	old := lookup
	defer func() { lookup = old }()
	var answer string
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP(answer)}, nil }
	dial := func(addr string) error {
		c, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", addr)
		if err == nil {
			c.Close()
		}
		return err
	}
	refused := func(ip, addr string) {
		t.Helper()
		answer = ip
		if err := dial(addr); !errors.Is(err, ErrAddressRefused) {
			t.Errorf("%s at %s: got %v, want refused", addr, ip, err)
		}
	}

	// Without a usable range or the switch, nothing opens.
	t.Setenv(EnvAllowFakeIP, "")
	t.Setenv(EnvFakeIPRanges, "10.0.0.0/8")
	refused("100.64.0.5", "image.tmdb.org:443")
	refused("198.18.0.5", "image.tmdb.org:443")

	// Naming a range is enough: no second switch to forget.
	t.Setenv(EnvFakeIPRanges, "100.64.0.0/10,fd00::/8")
	for ip, want := range map[string]string{"100.64.0.5": "100.64.0.5:443", "fd12::5": "[fd12::5]:443", "198.18.0.5": "198.18.0.5:443"} {
		answer = ip
		if err := dial("image.tmdb.org:443"); err != nil {
			t.Errorf("%s: %v", ip, err)
		} else if got := <-to; got != want {
			t.Errorf("%s went to %s", ip, got)
		}
	}
	refused("100.64.0.5", "evil.example:443")
	refused("100.64.0.5", "image.tmdb.org:80")
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "100.100.100.200", "fd00:ec2::254"} {
		refused(ip, "image.tmdb.org:443")
	}
}

// TRaSH Guides, Trakt and trailers go out through Go's shared transport,
// whose policy takes fake addresses without any setting. The docs say so.
func TestSharedTransportTakesFakeAddresses(t *testing.T) {
	for _, ip := range []string{"198.18.0.5", "100.64.0.5", "fd12::5"} {
		if !NotMetadata(net.ParseIP(ip)) {
			t.Errorf("%s refused", ip)
		}
	}
}

// A refusal in a custom range is named as a fake address, so Status shows
// the host to fix, like one in 198.18.0.0/15.
func TestCustomRangeRefusalIsNamed(t *testing.T) {
	proxyStandIn(t)
	old := lookup
	defer func() { lookup = old }()
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("100.64.0.5")}, nil }
	t.Setenv(EnvAllowFakeIP, "")
	t.Setenv(EnvFakeIPRanges, "100.64.0.0/10")
	_, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", "evil.example:443")
	var fe *FakeIPError
	if !errors.As(err, &fe) || fe.Host != "evil.example" || !FakeIPSeen("evil.example") {
		t.Fatalf("got %v", err)
	}
	t.Setenv(EnvFakeIPRanges, "")
	if IsFakeIP(net.ParseIP("100.64.0.5")) {
		t.Error("CGNAT counted as fake with no range set")
	}
}

// A whole request, as a built-in client makes it, reaches a host behind a
// custom range.
func TestBuiltinClientThroughCustomRange(t *testing.T) {
	to := proxyStandIn(t)
	old := lookup
	defer func() { lookup = old }()
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("100.64.7.7")}, nil }
	t.Setenv(EnvAllowFakeIP, "")
	t.Setenv(EnvFakeIPRanges, "100.64.0.0/10")
	cl := &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: BuiltinDialer(PublicOnly)}}
	go func() {
		resp, err := cl.Get("http://api.themoviedb.org:443/3/movie/1")
		if err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case got := <-to:
		if got != "100.64.7.7:443" {
			t.Fatalf("went to %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refused")
	}
}

// Through the app proxy, a 198.18.0.0/15 refusal is named too (it was a
// bare refusal before, so Status showed nothing).
func TestProxyPathNamesFakeRefusal(t *testing.T) {
	proxyStandIn(t)
	old := lookup
	defer func() { lookup = old }()
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("198.18.0.9")}, nil }
	t.Setenv(EnvAllowFakeIP, "")
	t.Setenv(EnvFakeIPRanges, "")
	_, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", "image.tmdb.org:443")
	var fe *FakeIPError
	if !errors.As(err, &fe) || !errors.Is(err, ErrAddressRefused) {
		t.Fatalf("got %v", err)
	}
	lookup = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("10.0.0.1")}, nil }
	if _, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", "image.tmdb.org:443"); errors.As(err, &fe) {
		t.Fatalf("private address named fake: %v", err)
	}
}
