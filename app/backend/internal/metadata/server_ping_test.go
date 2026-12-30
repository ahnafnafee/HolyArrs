package metadata

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A connection to the metadata server whose line went silent is closed by the
// ping check, so the next request goes out on a new one instead of hanging.
func TestServerTransportDropsASilentConnection(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "answer "+r.Proto)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	line := newDeadLine(t, srv.Listener.Addr().String())
	tr := NewServerTransport((&net.Dialer{}).DialContext)
	if tr.HTTP2 == nil || tr.HTTP2.SendPingTimeout <= 0 {
		t.Fatal("the metadata server pool has no ping check")
	}
	tr.HTTP2.SendPingTimeout, tr.HTTP2.PingTimeout = 100*time.Millisecond, 200*time.Millisecond
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	c := &http.Client{Timeout: 3 * time.Second, Transport: tr}
	url := "https://" + line.ln.Addr().String()
	if got := read(t, c, url); got != "answer HTTP/2.0" {
		t.Fatalf("first read got %q, want an HTTP/2 answer", got)
	}
	line.cutAll()
	time.Sleep(600 * time.Millisecond) // ping sent, unanswered, connection closed
	start := time.Now()
	if got := read(t, c, url); got != "answer HTTP/2.0" || line.dials.Load() != 2 {
		t.Fatalf("got %q over %d connections, want the answer on a second", got, line.dials.Load())
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("read after the line went silent took %v", d)
	}
}
