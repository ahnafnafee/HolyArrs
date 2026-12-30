package hooks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Only a few large answers are read at once: the next one waits until one is
// done, and a small answer never waits.
func TestLargeAnswersTakeTurns(t *testing.T) {
	g := newRig(t, map[string][]string{"p": {Scopes[Pages]}})
	// start sends an answer nobody waits for, so a fully read one gets 404.
	start := func(size int) (finish func(), code chan int) {
		pr, pw := io.Pipe()
		code = make(chan int, 1)
		go func() {
			r := httptest.NewRequest(http.MethodPost, PathPrefix+"pages", pr)
			w := httptest.NewRecorder()
			g.mux.ServeHTTP(w, r.WithContext(webserver.ContextWith(r.Context(), *plug("p"))))
			code <- w.Code
		}()
		end := make(chan struct{})
		go func() {
			_, _ = io.WriteString(pw, `{"job":"x","data":"`+strings.Repeat("a", size))
			<-end
			_, _ = io.WriteString(pw, `"}`)
		}()
		return func() { close(end) }, code
	}
	want := func(name string, code chan int) {
		t.Helper()
		select {
		case c := <-code:
			if c != http.StatusNotFound {
				t.Fatalf("%s: status %d, want 404", name, c)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s was never read", name)
		}
	}
	reading := func(n int) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); len(g.h.large) != n; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d large answers are being read, want %d", len(g.h.large), n)
			}
		}
	}

	var finish []func()
	var codes []chan int
	for range largeAtOnce {
		f, c := start(2 << 20)
		finish, codes = append(finish, f), append(codes, c)
	}
	reading(largeAtOnce)
	f, next := start(2 << 20)
	f()
	f, small := start(1000)
	f()
	want("a small answer beside large ones", small)
	select {
	case c := <-next:
		t.Fatalf("one large answer too many was read: %d", c)
	case <-time.After(100 * time.Millisecond):
	}
	finish[0]()
	want("the first large answer", codes[0])
	want("the waiting large answer", next)
	for i := 1; i < largeAtOnce; i++ {
		finish[i]()
		want("a large answer", codes[i])
	}
	reading(0)
}
