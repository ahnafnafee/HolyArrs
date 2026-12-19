package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestHolyArrsAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"api.holyarrs.com:443": true, "updates.holyarrs.com:443": true,
		"holyarrs.com:443": true, "API.HolyArrs.com.:443": true,
		"notholyarrs.com:443": false, "indexer.example.org:443": false, "10.0.0.5:8080": false,
		"controlplane.tailscale.com:443": false, "plex.tv:443": false, "api.themoviedb.org:443": false,
	} {
		if got := HolyArrsAddr(addr); got != want {
			t.Errorf("HolyArrsAddr(%q) = %v, want %v", addr, got, want)
		}
	}
}

// recorder is a test server that keeps the Host of every request.
func recorder(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var hosts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hosts = append(hosts, r.Host)
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), hosts...) }
}

// Offline mode refuses every HolyArrs address at the dialer and leaves the
// owner's own services alone.
func TestOfflineBlocksOnlyHolyArrs(t *testing.T) {
	holy, holyHits := recorder(t)
	own, ownHits := recorder(t)
	holyExtra.Store(holy.Listener.Addr().String(), true) // stands in for a marked HolyArrs address
	t.Cleanup(func() { holyExtra.Delete(holy.Listener.Addr().String()) })
	cl := &http.Client{Transport: &http.Transport{DialContext: PolicyDialer(func(net.IP) bool { return true }).DialContext}}

	t.Setenv(EnvOffline, "on")
	if _, err := cl.Get(holy.URL + "/v1/ip"); !errors.Is(err, ErrOffline) {
		t.Fatalf("HolyArrs address while offline: err = %v, want ErrOffline", err)
	}
	if res, err := cl.Get(own.URL + "/api"); err != nil {
		t.Fatalf("own service while offline: %v", err)
	} else {
		res.Body.Close()
	}
	// Built-in names are refused before any lookup.
	old := lookup
	lookup = func(context.Context, string) ([]net.IP, error) {
		t.Fatal("looked up a HolyArrs name while offline")
		return nil, nil
	}
	t.Cleanup(func() { lookup = old })
	for _, a := range []string{"api.holyarrs.com:443", "updates.holyarrs.com:443"} {
		if _, err := BuiltinDialer(PublicOnly)(context.Background(), "tcp", a); !errors.Is(err, ErrOffline) {
			t.Errorf("dial %s: err = %v, want ErrOffline", a, err)
		}
	}
	if n := len(holyHits()); n != 0 {
		t.Fatalf("HolyArrs address got %d requests while offline", n)
	}
	if n := len(ownHits()); n != 1 {
		t.Fatalf("own service got %d requests, want 1", n)
	}

	t.Setenv(EnvOffline, "")
	if res, err := cl.Get(holy.URL + "/v1/ip"); err != nil {
		t.Fatalf("HolyArrs address with offline mode off: %v", err)
	} else {
		res.Body.Close()
	}
}

// A configured address is marked only when its host is a HolyArrs one: an
// owner's own server set there is never blocked by offline mode.
func TestAddHolyArrsURLOnlyHolyArrsHosts(t *testing.T) {
	t.Cleanup(func() { holyExtra.Clear() })
	for _, u := range []string{"http://192.168.1.5:8080/plugins/", "https://mirror.example.com/", "https://holyarrs.com.example.net/"} {
		AddHolyArrsURL(u)
	}
	t.Setenv(EnvOffline, "on")
	for _, a := range []string{"192.168.1.5:8080", "mirror.example.com:443", "holyarrs.com.example.net:443"} {
		if HolyArrsAddr(a) || offlineRefused(a) != nil {
			t.Errorf("%s is blocked; an owner's own host must not be", a)
		}
	}
	AddHolyArrsURL("https://lab.holyarrs.com:8443/")
	if !HolyArrsAddr("lab.holyarrs.com:8443") || !errors.Is(offlineRefused("lab.holyarrs.com:8443"), ErrOffline) {
		t.Error("a HolyArrs host on its own port is not blocked")
	}
}

// An address without a port still counts by its name.
func TestHolyArrsAddrWithoutPort(t *testing.T) {
	for a, want := range map[string]bool{"api.holyarrs.com": true, "holyarrs.com.": true, "example.com": false, "[::1]": false} {
		if got := HolyArrsAddr(a); got != want {
			t.Errorf("HolyArrsAddr(%q) = %v, want %v", a, got, want)
		}
	}
}
