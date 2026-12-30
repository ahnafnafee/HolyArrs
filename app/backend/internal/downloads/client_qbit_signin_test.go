package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQbitSignInCoalescesConcurrentCalls(t *testing.T) {
	var hits atomic.Int32
	entered := make(chan struct{}, 5)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			hits.Add(1)
			entered <- struct{}{}
			<-release
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Ok."))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	q := &Qbittorrent{base: srv.URL, http: srv.Client(), user: "u", pass: "p"}
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = q.signIn(context.Background())
		}(i)
	}
	<-entered
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d failed: %v", i, err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced login request, got %d", got)
	}
}
