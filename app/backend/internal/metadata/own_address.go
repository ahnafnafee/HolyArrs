package metadata

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// addressTimeout bounds one "what is my address" call.
const addressTimeout = 5 * time.Second

// OwnAddresses asks the metadata server's address which public address this install
// comes from, once over IPv4 and once over IPv6 (a network may have only
// one). The call carries no credential. It answers ErrSourceOff unless
// details come from the HolyArrs server.
func (h *Hosted) OwnAddresses(ctx context.Context) ([]string, error) {
	if h.Modes != nil && !h.Modes.Server() {
		return nil, ErrSourceOff
	}
	allow := outbound.PublicOnly
	if h.allowLocal {
		allow = outbound.MetadataServiceLocal
	}
	return addressesFrom(ctx, h.Service.Base(), allow)
}

func addressesFrom(ctx context.Context, base string, allow func(net.IP) bool) ([]string, error) {
	var (
		wg   sync.WaitGroup
		ips  [2]string
		errs [2]error
	)
	for i, network := range []string{"tcp4", "tcp6"} {
		wg.Add(1)
		go func(i int, network string) {
			defer wg.Done()
			ips[i], errs[i] = addressOver(ctx, base, network, allow)
		}(i, network)
	}
	wg.Wait()
	out := []string{}
	for _, ip := range ips {
		if ip != "" && !slices.Contains(out, ip) {
			out = append(out, ip)
		}
	}
	if len(out) == 0 {
		return nil, errs[0]
	}
	return out, nil
}

// addressPaths are asked in turn: Cloudflare's trace, which answers on every
// address it fronts (api.holyarrs.com) without reaching the server, then the
// server's own /metadata/v1/ip for a metadata server not behind Cloudflare.
var addressPaths = []string{"/cdn-cgi/trace", "/metadata/v1/ip"}

func addressOver(ctx context.Context, base, network string, allow func(net.IP) bool) (string, error) {
	dialer := outbound.BuiltinDialer(allow)
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
		return dialer(ctx, network, addr)
	}}
	cl := &http.Client{Timeout: addressTimeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var err error
	for _, path := range addressPaths {
		var ip string
		if ip, err = askAddress(ctx, cl, base+path); err == nil {
			return ip, nil
		}
	}
	return "", err
}

// askAddress reads one answer: the trace's "ip=" line, or {"ip": "..."}.
func askAddress(ctx context.Context, cl *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode != http.StatusOK {
		return "", ErrServiceBusy
	}
	raw := ""
	var body struct {
		IP string `json:"ip"`
	}
	if json.Unmarshal(b, &body) == nil {
		raw = body.IP
	} else {
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ip="); ok {
				raw = v
			}
		}
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return "", ErrServiceBusy
	}
	return ip.Unmap().String(), nil
}
