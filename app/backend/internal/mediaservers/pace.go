package mediaservers

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Load on a media server: every request reuses connections, and the
// scheduled jobs share one pace per server, so however many of them run they
// send at most paceAtOnce requests at a time, one start every paceEvery, and
// wait longer while the server answers slowly. A request that gets no answer
// is tried again after a wait, so a busy moment does not end a whole walk.
// What a person is waiting for (a link, a test, a folder refresh) is not paced.
var (
	paceEvery  = 100 * time.Millisecond
	paceAtOnce = 2
	paceSlow   = 2 * time.Second  // an answer slower than this slows the next
	paceMost   = 10 * time.Second // the longest wait slowness adds
	retryWaits = []time.Duration{10 * time.Second, 40 * time.Second}
)

type backgroundKey struct{}

// background marks ctx as a scheduled job's: its requests are paced.
func background(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

func isBackground(ctx context.Context) bool { return ctx.Value(backgroundKey{}) != nil }

// pace is one server's shared pace.
type pace struct {
	slots chan struct{}
	mu    sync.Mutex
	next  time.Time
	slow  time.Duration
}

// wait holds a background request until the server's pace admits it; the
// returned func reports how long the answer took.
func (l *Linker) wait(ctx context.Context, m domain.MediaServer) (func(), error) {
	if !isBackground(ctx) {
		return func() {}, nil
	}
	v, _ := l.paces.LoadOrStore(m.ID, &pace{slots: make(chan struct{}, paceAtOnce)})
	p := v.(*pace)
	select {
	case p.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p.mu.Lock()
	start := time.Now()
	if p.next.After(start) {
		start = p.next
	}
	p.next = start.Add(paceEvery + p.slow)
	p.mu.Unlock()
	if d := time.Until(start); d > 0 {
		select {
		case <-time.After(d):
		case <-ctx.Done():
			<-p.slots
			return nil, ctx.Err()
		}
	}
	began := time.Now()
	return func() {
		took := time.Since(began)
		p.mu.Lock()
		if took > paceSlow {
			p.slow = min(took, paceMost)
		} else {
			p.slow /= 2
		}
		p.mu.Unlock()
		<-p.slots
	}, nil
}

// noAnswer marks a failure worth another try: the server was not reached,
// was too busy or answered with its own error.
type noAnswer struct{ error }

func (e noAnswer) Unwrap() error { return e.error }

// sleepToRetry waits before the next try of a background read; false means
// give up.
func sleepToRetry(ctx context.Context, method string, try int, err error) bool {
	var na noAnswer
	if !isBackground(ctx) || method != http.MethodGet || try >= len(retryWaits) || !errors.As(err, &na) {
		return false
	}
	select {
	case <-time.After(retryWaits[try]):
		return true
	case <-ctx.Done():
		return false
	}
}

// The two shared clients, by network rule, so connections are kept and used
// again. They never follow redirects (the token stays with the server).
var localClient, publicClient = newClient(true), newClient(false)

func newClient(local bool) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = dialer(domain.MediaServer{AllowLocal: local})
	t.MaxIdleConnsPerHost = 4
	t.IdleConnTimeout = 30 * time.Second
	return &http.Client{Timeout: 20 * time.Second, Transport: t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// client reaches the local network only when the server may.
func client(m domain.MediaServer) *http.Client {
	if m.AllowLocal {
		return localClient
	}
	return publicClient
}
