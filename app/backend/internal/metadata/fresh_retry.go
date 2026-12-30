package metadata

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

// tmdbHost is where freshRetry applies: the one source whose answer times
// were measured.
const tmdbHost = "api.themoviedb.org"

// tmdbFirstTry is how long a TMDB read may wait for an answer on a connection
// kept from an earlier request. Over 491 lookups on one home line, 99 in 100
// were answered within 1.3 seconds and the rest of the answers came within
// 1.5; the others hung until the timeout, on a connection that was dead.
const tmdbFirstTry = 1300 * time.Millisecond

// freshRetry gives up on a read sent down a kept connection that host has not
// answered within wait, and asks once more on a new one. A read on a new
// connection has only the caller's own time limit, so a slow server or line
// is still waited for.
type freshRetry struct {
	// next is swapped for a copy with no connections when a kept one hangs.
	next atomic.Pointer[http.Transport]
	host string
	wait time.Duration
}

func newFreshRetry(t *http.Transport) *freshRetry {
	return newFreshRetryFor(t, tmdbHost, tmdbFirstTry)
}

func newFreshRetryFor(t *http.Transport, host string, wait time.Duration) *freshRetry {
	f := &freshRetry{host: host, wait: wait}
	f.next.Store(t)
	return f
}

func (f *freshRetry) RoundTrip(req *http.Request) (*http.Response, error) {
	tr := f.next.Load()
	if req.Method != http.MethodGet || req.URL.Hostname() != f.host {
		return tr.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	var clock atomic.Pointer[time.Timer]
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(c httptrace.GotConnInfo) {
		var t *time.Timer
		if c.Reused {
			t = time.AfterFunc(f.wait, cancel)
		}
		// The transport itself can move on from a kept connection that was closed.
		if old := clock.Swap(t); old != nil {
			old.Stop()
		}
	}})
	resp, err := tr.RoundTrip(req.Clone(ctx))
	if t := clock.Load(); t == nil || t.Stop() {
		if err != nil {
			cancel()
			return nil, err
		}
		resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
		return resp, nil
	}
	if err == nil {
		_ = resp.Body.Close() // answered just as the time ran out
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	// The kept connections may all be dead. Over HTTP/2 the one that hung is
	// not idle while it carries another read, so closing idle ones would leave
	// it in use. Later reads and this second try go to a copy of the transport
	// with no connections; the old one's close after its idle time.
	fresh := tr.Clone()
	if !f.next.CompareAndSwap(tr, fresh) {
		fresh = f.next.Load() // another read swapped it first
	}
	return fresh.RoundTrip(req)
}

// cancelBody ends the request's context once its answer has been read.
type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}
