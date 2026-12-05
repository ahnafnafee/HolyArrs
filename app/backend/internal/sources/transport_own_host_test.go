package sources

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A Source that may reach the local network reaches only its own address
// there, also through a proxy: a Release link on another local name is refused.
func TestProxiedTransportKeepsTheSourcesOwnLocalHost(t *testing.T) {
	src := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("file")) })
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(src.URL, "http://"))
	addr, seen := connectProxy(t, strings.TrimPrefix(src.URL, "http://"))
	pu, _ := url.Parse("http://" + addr)
	rt := Transport(Config{URL: "http://own.test:" + port + "/api", Proxy: pu, ProxyAllowLocal: true, AllowLocal: true,
		resolve: fakeDNS(map[string][]string{"own.test": {"127.0.0.1"}, "other.test": {"127.0.0.1"}})})
	h := &http.Client{Transport: rt}
	get := func(raw string) error {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, raw, nil)
		resp, err := h.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	if err := get("http://own.test:" + port + "/x.torrent"); err != nil {
		t.Fatalf("the Source's own address: %v", err)
	}
	seen.Delete("connect")
	h.CloseIdleConnections()
	if err := get("http://other.test:" + port + "/x.torrent"); err == nil {
		t.Fatal("another local name was reached through the proxy")
	}
	if _, ok := seen.Load("connect"); ok {
		t.Fatal("the proxy was asked for another local address")
	}
}
