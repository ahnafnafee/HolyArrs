package metadata

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hangServer answers every request but the one numbered hang, counted from 1.
func hangServer(t *testing.T, hang int32) (*httptest.Server, *atomic.Int32, chan struct{}) {
	t.Helper()
	var asked atomic.Int32
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only a server that has read the whole request notices the client leaving.
		_, _ = io.Copy(io.Discard, r.Body)
		if asked.Add(1) == hang {
			<-r.Context().Done()
			close(closed)
			return
		}
		_, _ = io.WriteString(w, "answer")
	}))
	t.Cleanup(srv.Close)
	return srv, &asked, closed
}

// read asks once and returns the answer.
func read(t *testing.T, c *http.Client, url string) string {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func retryClient(srv *httptest.Server, wait time.Duration) *http.Client {
	host := strings.Split(strings.TrimPrefix(srv.URL, "http://"), ":")[0]
	return &http.Client{Timeout: 5 * time.Second, Transport: newFreshRetryFor(&http.Transport{}, host, wait)}
}

func TestFreshRetryAsksAgainWhenAKeptConnectionHangs(t *testing.T) {
	srv, asked, closed := hangServer(t, 2)
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL) // leaves a connection behind
	if got := read(t, c, srv.URL); got != "answer" || asked.Load() != 3 {
		t.Fatalf("got %q after %d requests, want the answer on the third", got, asked.Load())
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the hung connection was not closed")
	}
}

// A slow server is asked once on a new connection, and waited for when a read
// on a kept one is repeated.
func TestFreshRetryWaitsForASlowServer(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "slow")
	}))
	defer srv.Close()
	c := retryClient(srv, 50*time.Millisecond)
	for i, want := range []int32{1, 3} {
		if got := read(t, c, srv.URL); got != "slow" || asked.Load() != want {
			t.Fatalf("read %d: got %q after %d requests, want %d", i+1, got, asked.Load(), want)
		}
	}
}

// The body may take longer than the first try's limit once the answer began.
func TestFreshRetryLeavesALongAnswerAlone(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = io.WriteString(w, "first ")
		w.(http.Flusher).Flush()
		time.Sleep(400 * time.Millisecond)
		_, _ = io.WriteString(w, "last")
	}))
	defer srv.Close()
	c := retryClient(srv, 200*time.Millisecond)
	read(t, c, srv.URL)
	if got := read(t, c, srv.URL); got != "first last" || asked.Load() != 2 {
		t.Fatalf("got %q after %d requests", got, asked.Load())
	}
}

func TestFreshRetryNeverRepeatsAWrite(t *testing.T) {
	srv, asked, _ := hangServer(t, 2)
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, nil)
	if resp, err := c.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a write was answered, so it was sent twice")
	}
	if asked.Load() != 2 {
		t.Fatalf("the server was asked %d times, want the read and one write", asked.Load())
	}
}

func TestFreshRetryOnlyForItsHost(t *testing.T) {
	srv, asked, _ := hangServer(t, 2)
	c := &http.Client{Timeout: 300 * time.Millisecond, Transport: newFreshRetryFor(&http.Transport{}, tmdbHost, 50*time.Millisecond)}
	read(t, c, srv.URL)
	if resp, err := c.Get(srv.URL); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a read from another host was asked again")
	}
	if asked.Load() != 2 {
		t.Fatalf("the server was asked %d times, want 2", asked.Load())
	}
}

// gaveUp is a caller's context that has ended without its Done channel
// closing, as when the caller gives up just as the first try runs out.
type gaveUp struct {
	context.Context
	done *atomic.Bool
}

func (g gaveUp) Err() error {
	if g.done.Load() {
		return context.Canceled
	}
	return nil
}

func TestFreshRetryNotForACallerThatGaveUp(t *testing.T) {
	var asked atomic.Int32
	var done atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 2 {
			done.Store(true)
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, "answer")
	}))
	defer srv.Close()
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL)
	// Straight to the transport: a client time limit would hide this context.
	req, _ := http.NewRequestWithContext(gaveUp{context.Background(), &done}, http.MethodGet, srv.URL, nil)
	if resp, err := c.Transport.RoundTrip(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a caller that gave up was answered")
	}
	if asked.Load() != 2 {
		t.Fatalf("the server was asked %d times, want 2", asked.Load())
	}
}

// A kept connection the server closed is left for a new one by the transport
// itself; the read on the new one is then waited for.
func TestFreshRetryWaitsAfterTheTransportMovesOn(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch asked.Add(1) {
		case 2:
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
			return
		case 3:
			time.Sleep(200 * time.Millisecond)
		}
		_, _ = io.WriteString(w, "answer")
	}))
	defer srv.Close()
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL)
	if got := read(t, c, srv.URL); got != "answer" || asked.Load() != 3 {
		t.Fatalf("got %q after %d requests, want the answer on the third", got, asked.Load())
	}
}

// deadLine passes bytes between a client and a server until cut, after which
// every connection already open drops them without closing, as a home router
// does. Connections opened later work.
type deadLine struct {
	ln    net.Listener
	mu    sync.Mutex
	open  []net.Conn
	cut   []*atomic.Bool
	dials atomic.Int32
}

func newDeadLine(t *testing.T, target string) *deadLine {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d := &deadLine{ln: ln}
	t.Cleanup(func() {
		_ = ln.Close()
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, c := range d.open {
			_ = c.Close()
		}
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s, err := net.Dial("tcp", target)
			if err != nil {
				_ = c.Close()
				continue
			}
			d.dials.Add(1)
			cut := &atomic.Bool{}
			d.mu.Lock()
			d.open = append(d.open, c, s)
			d.cut = append(d.cut, cut)
			d.mu.Unlock()
			go pass(s, c, cut)
			go pass(c, s, cut)
		}
	}()
	return d
}

func pass(dst, src net.Conn, cut *atomic.Bool) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}
		if !cut.Load() {
			_, _ = dst.Write(buf[:n])
		}
	}
}

func (d *deadLine) cutAll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.cut {
		c.Store(true)
	}
}

// Over HTTP/2 the connection that hung is not idle while it carries another
// read, so the second try must not be sent down it again.
func TestFreshRetryAsksAgainOverHTTP2(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			<-release
			return
		}
		_, _ = io.WriteString(w, "answer "+r.Proto)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer close(release)
	line := newDeadLine(t, srv.Listener.Addr().String())
	tr := publicTransport(true)
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	c := &http.Client{Timeout: 5 * time.Second, Transport: newFreshRetryFor(tr, "127.0.0.1", 200*time.Millisecond)}
	url := "https://" + line.ln.Addr().String()
	if got := read(t, c, url); got != "answer HTTP/2.0" {
		t.Fatalf("first read got %q, want an HTTP/2 answer", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slow, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+"/slow", nil)
	go func() {
		if resp, err := tr.RoundTrip(slow); err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the slow read was not sent")
	}
	line.cutAll()
	if got := read(t, c, url); got != "answer HTTP/2.0" || line.dials.Load() != 2 {
		t.Fatalf("got %q over %d connections, want the answer on a second", got, line.dials.Load())
	}
	// The dead connection still carries the slow read; later reads leave it.
	for i := 0; i < 3; i++ {
		start := time.Now()
		if got := read(t, c, url); got != "answer HTTP/2.0" || time.Since(start) > 150*time.Millisecond {
			t.Fatalf("read %d after the retry took %v", i+1, time.Since(start))
		}
	}
	if n := line.dials.Load(); n != 2 {
		t.Fatalf("%d connections, want later reads on the second", n)
	}
}
