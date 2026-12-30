package metadata

import (
	"context"
	"net"
	"net/http"
	"time"
)

// NewServerTransport is the one connection pool an install keeps to the
// metadata server: HTTP/2 over TLS (a custom dialer turns Go's HTTP/2 off
// unless asked for), connections kept open between requests, so text
// answers and pictures share one warm connection instead of a TLS setup
// each. dial is the address policy (public addresses only, or the local
// network for a lab server).
func NewServerTransport(dial func(ctx context.Context, network, addr string) (net.Conn, error)) *http.Transport {
	return &http.Transport{
		Proxy:                  nil, // the policy must see the real address
		DialContext:            dial,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           32,
		MaxIdleConnsPerHost:    16,
		MaxConnsPerHost:        16,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  30 * time.Second, // above tmdbAttempt: a slow answer can take 20 s or more
		ExpectContinueTimeout:  time.Second,
		MaxResponseHeaderBytes: 32 << 10,
		// A ping on a quiet connection keeps a home router from dropping it, and
		// one with no answer is closed instead of holding the next request.
		HTTP2: &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 5 * time.Second},
	}
}

// HostRoute sends requests for one host through its own transport (the
// metadata server's pool) and every other request through rest.
type HostRoute struct {
	Host string
	Via  http.RoundTripper
	Rest http.RoundTripper
}

func (h HostRoute) RoundTrip(req *http.Request) (*http.Response, error) {
	if h.Via != nil && h.Host != "" && req.URL.Host == h.Host {
		return h.Via.RoundTrip(req)
	}
	return h.Rest.RoundTrip(req)
}
