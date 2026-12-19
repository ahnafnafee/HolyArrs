package outbound

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
)

// EnvOffline turns offline mode on: HOLYARRS_OFFLINE=on (or true, 1, yes).
// HolyArrs then never calls an address HolyArrs runs (HolyArrsAddr). The
// owner's own services (indexers, download clients, media servers,
// Tailscale) are not touched.
const EnvOffline = "HOLYARRS_OFFLINE"

// ErrOffline is the dial error for a HolyArrs address while offline mode is on.
var ErrOffline = errors.New("offline mode is on")

// Offline says HOLYARRS_OFFLINE is on.
func Offline() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvOffline))) {
	case "on", "true", "1", "yes":
		return true
	}
	return false
}

// holyExtra are the host:port pairs of HolyArrs addresses set by the Docker
// settings (a lab metadata server, a plugin list elsewhere).
var holyExtra sync.Map

// AddHolyArrsURL marks a configured HolyArrs address (metadata server,
// plugin, theme or site card list, update list) so offline mode blocks it
// too. Only a HolyArrs host is marked; one set to any other host (the
// owner's own mirror) is ignored, so offline never blocks it.
func AddHolyArrsURL(raw string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || !holyHost(u.Hostname()) {
		return // the owner's own server is never blocked
	}
	holyExtra.Store(strings.ToLower(urlAddr(u)), true)
}

// urlAddr is u's host:port, with the scheme's port when none is written.
func urlAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// HolyArrsAddr says host:port is an address HolyArrs runs: holyarrs.com and
// every name below it, the old metadata name, or one marked with
// AddHolyArrsURL.
func HolyArrsAddr(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// No port: only the HolyArrs names count (marked ones carry a port).
		return holyHost(strings.Trim(addr, "[]"))
	}
	if holyHost(host) {
		return true
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	_, ok := holyExtra.Load(net.JoinHostPort(host, port))
	return ok
}

// holyHost says host is holyarrs.com, a name below it, or the old metadata name.
func holyHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	return host == "holyarrs.com" || strings.HasSuffix(host, ".holyarrs.com")
}

// OfflineRefused is offlineRefused for dialers outside this package (the
// plugin network proxy).
func OfflineRefused(addr string) error { return offlineRefused(addr) }

// offlineRefused answers ErrOffline when offline mode is on and addr is a
// HolyArrs address. Every PolicyDialer and BuiltinDialer asks it first, so
// it is the one place no call to HolyArrs slips past.
func offlineRefused(addr string) error {
	if Offline() && HolyArrsAddr(addr) {
		return ErrOffline
	}
	return nil
}
