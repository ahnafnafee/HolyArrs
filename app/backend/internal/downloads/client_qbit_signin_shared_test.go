package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// lapsedQbit asks for a sign-in on every call until one succeeded. login
// answers the nth sign-in.
func lapsedQbit(t *testing.T, login func(n int32, w http.ResponseWriter, r *http.Request) bool) (srv *httptest.Server, asked, logins *atomic.Int32) {
	t.Helper()
	asked, logins = new(atomic.Int32), new(atomic.Int32)
	var in atomic.Bool
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_ = r.ParseForm()
			if login(logins.Add(1), w, r) {
				in.Store(true)
			}
		case in.Load():
			_, _ = w.Write([]byte("v5.1.2"))
		default:
			w.WriteHeader(http.StatusForbidden)
			asked.Add(1)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, asked, logins
}

// A page that is closed, or runs out of time, while its sign-in is on the way
// must not make the check that waits for the same sign-in mark qBittorrent as
// unreachable.
func TestQbitLeftSignInDoesNotFailTheOthers(t *testing.T) {
	for name, page := range map[string]func() (context.Context, context.CancelFunc){
		"page closed": func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
		"out of time": func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 400*time.Millisecond)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			started := make(chan struct{})
			srv, asked, logins := lapsedQbit(t, func(n int32, rw http.ResponseWriter, r *http.Request) bool {
				if n == 1 {
					close(started)
					<-r.Context().Done()
					return false
				}
				rw.WriteHeader(http.StatusNoContent)
				return true
			})
			id := w.addDownloader(t, &domain.Downloader{Name: "Lapsed", Adapter: "qbittorrent", Protocol: "torrent", URL: srv.URL, Username: "u", AllowLocal: true})
			m.Engine = func(d domain.Downloader) (Engine, error) {
				return protectEngine(NewQbittorrentLogin(d.URL, d.Username, "p", srv.Client()), d, t.Name()), nil
			}
			d := w.downloader(t, id)

			ctx, leave := page()
			defer leave()
			var wg sync.WaitGroup
			var pageErr, checkErr error
			wg.Go(func() {
				pageErr = m.ControlEngine(ctx, d, func(e Engine) error { _, err := e.Health(ctx); return err })
			})
			<-started
			wg.Go(func() { _, checkErr = m.Check(context.Background(), d) })
			waitFor(t, func() bool { return asked.Load() == 2 })
			time.Sleep(50 * time.Millisecond) // the check now waits for the page's sign-in
			if name == "page closed" {
				leave()
			}
			wg.Wait()

			if pageErr == nil {
				t.Fatal("the page's own call should have ended with it")
			}
			if got := w.downloader(t, id); checkErr != nil || got.State != "ok" || got.FailCount != 0 || got.BackoffUntil != nil {
				t.Fatalf("check: %v; Downloader %s, %d failures, rests until %v, %q", checkErr, got.State, got.FailCount, got.BackoffUntil, got.LastError)
			}
			if logins.Load() != 2 {
				t.Fatalf("%d sign-ins, want the page's and one more", logins.Load())
			}
		})
	}
}

// Wrong details are sent once for all that wait, so they don't add up to a ban.
func TestQbitRefusedSignInIsSharedOnce(t *testing.T) {
	release := make(chan struct{})
	srv, asked, logins := lapsedQbit(t, func(_ int32, w http.ResponseWriter, _ *http.Request) bool {
		<-release
		w.WriteHeader(http.StatusUnauthorized)
		return false
	})
	q := NewQbittorrentLogin(srv.URL, "u", "wrong", srv.Client())
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = q.Health(context.Background()) })
	}
	waitFor(t, func() bool { return asked.Load() >= 8 })
	close(release)
	wg.Wait()
	for _, err := range errs {
		if !errors.Is(err, ErrAuth) {
			t.Fatalf("got %v, want the refused sign-in", err)
		}
	}
	if logins.Load() != 1 {
		t.Fatalf("wrong details sent %d times", logins.Load())
	}
}
