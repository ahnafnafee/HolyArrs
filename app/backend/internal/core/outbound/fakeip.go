package outbound

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// fakeIPKeep is how long a fake-address refusal is still shown after the
// last time it happened.
const fakeIPKeep = 30 * time.Minute

// DialFunc is the shape of a transport's DialContext.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// FakeIPError is a dial refused because the name resolved into 198.18.0.0/15,
// the range Clash and Surge hand out in fake-IP mode. The range stays
// refused unless BuiltinDialer lets it through; the error names the cause.
type FakeIPError struct{ Host string }

func (e *FakeIPError) Error() string   { return FakeIPMessage(e.Host) }
func (e *FakeIPError) Is(t error) bool { return t == ErrAddressRefused }

// FakeIPMessage is the plain-words line for a fake-address refusal. For a
// built-in host while EnvAllowFakeIP is off it also names that setting.
func FakeIPMessage(host string) string {
	if fakeIPHosts[strings.ToLower(host)] && !fakeIPOn() {
		return "Your router or VPN is sending HolyArrs to a fake address (198.18.x.x). This usually comes from Clash or Surge. Add " + host + " to its direct list. If that doesn't help, set HOLYARRS_ALLOW_FAKEIP=1 and restart HolyArrs."
	}
	return "Your router or VPN is sending HolyArrs to a fake address (198.18.x.x). This usually comes from Clash or Surge. Add " + host + " to its direct list."
}

// fakeIPOn says the owner turned the exception on: EnvAllowFakeIP, or at
// least one usable EnvFakeIPRanges range (naming a range is asking for it).
func fakeIPOn() bool {
	if nets, _ := fakeIPRanges(); len(nets) > 0 {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvAllowFakeIP))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// errFakeIPAddr is what the policy dialer returns for an address in the
// fake range; WatchFakeIP turns it into a FakeIPError with the host name.
var errFakeIPAddr error = fakeIPAddr{}

type fakeIPAddr struct{}

func (fakeIPAddr) Error() string   { return "fake address refused by the network policy" }
func (fakeIPAddr) Is(t error) bool { return t == ErrAddressRefused }

var fakeRange = func() *net.IPNet { _, n, _ := net.ParseCIDR("198.18.0.0/15"); return n }()

// IsFakeIP says ip is in 198.18.0.0/15 or an EnvFakeIPRanges range.
func IsFakeIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if fakeRange.Contains(ip) {
		return true
	}
	nets, _ := fakeIPRanges()
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// EnvAllowFakeIP lets the owner of a fake-IP proxy reach fakeIPHosts when
// their names resolve into 198.18.0.0/15.
const EnvAllowFakeIP = "HOLYARRS_ALLOW_FAKEIP"

// EnvFakeIPRanges adds the owner's own fake-IP ranges to 198.18.0.0/15,
// for the same hosts. Setting it turns the exception on by itself.
const EnvFakeIPRanges = "HOLYARRS_FAKEIP_RANGES"

// fakeParents are the blocks a custom range must sit inside: shared,
// benchmarking and reserved IPv4, and unique local IPv6. None holds this
// machine, RFC 1918 or link-local; 100.64.0.0/10 and fc00::/7 can hold
// Tailscale or IPv6 home addresses, so only ranges the owner names count.
var fakeParents = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"100.64.0.0/10", "198.18.0.0/15", "240.0.0.0/4", "fc00::/7"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

// fakeIPRanges reads EnvFakeIPRanges: the ranges taken, and the entries
// left out.
func fakeIPRanges() (nets []*net.IPNet, bad []string) {
	for _, e := range strings.FieldsFunc(os.Getenv(EnvFakeIPRanges), func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		// Like Sonarr's Trusted Networks: an entry with host bits set is
		// a typo, so it is left out rather than widened.
		if ip, n, err := net.ParseCIDR(e); err == nil && ip.Equal(n.IP) && insideParent(n) {
			nets = append(nets, n)
		} else {
			bad = append(bad, e)
		}
	}
	return nets, bad
}

func insideParent(n *net.IPNet) bool {
	ones, bits := n.Mask.Size()
	for _, p := range fakeParents {
		if po, pb := p.Mask.Size(); bits == pb && ones >= po && p.Contains(n.IP) {
			return true
		}
	}
	return false
}

var logFakeIPOnce sync.Once

// BuiltinDialer is the dialer for HolyArrs's own calls to built-in hosts:
// PolicyDialer(allow) watched by WatchFakeIP. With EnvAllowFakeIP on, a
// fakeIPHosts name on port 443 may also resolve into 198.18.0.0/15 or an
// EnvFakeIPRanges range (never a cloud metadata address); every
// other name, port and address is judged by allow alone. It is checked on
// each dial, so a redirect to another host gets no exception.
func BuiltinDialer(allow func(net.IP) bool) DialFunc {
	strict := PolicyDialer(allow).DialContext
	custom, bad := fakeIPRanges()
	if !fakeIPOn() {
		if len(bad) > 0 {
			logFakeIPOnce.Do(func() {
				log.Printf("network: %s: left out %q: a range must be inside 100.64.0.0/10, 198.18.0.0/15, 240.0.0.0/4 or fc00::/7", EnvFakeIPRanges, bad)
			})
		}
		return WatchFakeIP(strict)
	}
	logFakeIPOnce.Do(func() {
		ranges := "198.18.0.0/15"
		for _, n := range custom {
			ranges += ", " + n.String()
		}
		log.Printf("network: %s is on: built-in detail, picture and update hosts may use %s", EnvAllowFakeIP, ranges)
		if len(bad) > 0 {
			log.Printf("network: %s: left out %q: a range must be inside 100.64.0.0/10, 198.18.0.0/15, 240.0.0.0/4 or fc00::/7", EnvFakeIPRanges, bad)
		}
	})
	fake := PolicyDialer(func(ip net.IP) bool {
		// The app proxy path asks only this, so metadata is refused here.
		if MetadataIP(ip) {
			return false
		}
		return IsFakeIP(ip) || allow(ip)
	}).DialContext
	return WatchFakeIP(func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, port, err := net.SplitHostPort(addr); err == nil && port == "443" && fakeIPHosts[strings.ToLower(host)] {
			return fake(ctx, network, addr)
		}
		return strict(ctx, network, addr)
	})
}

// fakeSeen keeps when each host was last refused for a fake address.
var fakeSeen = struct {
	mu    sync.Mutex
	hosts map[string]time.Time
}{hosts: map[string]time.Time{}}

// WatchFakeIP wraps dial so a refusal for a fake address comes back as a
// FakeIPError naming the host, and is remembered for FakeIPHost.
func WatchFakeIP(dial DialFunc) DialFunc {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		c, err := dial(ctx, network, addr)
		if err != nil {
			if errors.Is(err, errFakeIPAddr) {
				noteFakeIP(host, time.Now())
				return nil, &FakeIPError{Host: host}
			}
			return c, err
		}
		clearFakeIP(host)
		return c, nil
	}
}

// FakeIPHost is the host most lately refused for a fake address in the past
// half hour, or "" when none.
func FakeIPHost() string {
	fakeSeen.mu.Lock()
	defer fakeSeen.mu.Unlock()
	var host string
	var last time.Time
	for h, at := range fakeSeen.hosts {
		if time.Since(at) > fakeIPKeep {
			delete(fakeSeen.hosts, h)
		} else if at.After(last) {
			host, last = h, at
		}
	}
	return host
}

// FakeIPSeen says host was refused for a fake address in the past half hour
// and has not connected since.
func FakeIPSeen(host string) bool {
	fakeSeen.mu.Lock()
	defer fakeSeen.mu.Unlock()
	at, ok := fakeSeen.hosts[host]
	return ok && time.Since(at) <= fakeIPKeep
}

func noteFakeIP(host string, at time.Time) {
	fakeSeen.mu.Lock()
	fakeSeen.hosts[host] = at
	fakeSeen.mu.Unlock()
}

func clearFakeIP(host string) {
	fakeSeen.mu.Lock()
	delete(fakeSeen.hosts, host)
	fakeSeen.mu.Unlock()
}
