package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

const detailMagnet = "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01&dn=x"

func detailServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func wantKind(t *testing.T, err error, kind string) {
	t.Helper()
	var se *Error
	if !errors.As(err, &se) || se.Kind != kind {
		t.Fatalf("err = %v, want kind %s", err, kind)
	}
}

// A stored link naming another host, a private address or a mirror is only
// ever fetched from the Source's own site.
func TestDetailResolveStaysOnSourceHost(t *testing.T) {
	var other atomic.Int32
	evil := detailServer(t, func(w http.ResponseWriter, r *http.Request) { other.Add(1) })
	src := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/torrent/1/x/" {
			_, _ = w.Write([]byte(`<a href="` + detailMagnet + `">m</a>`))
			return
		}
		http.NotFound(w, r)
	})
	c := siteClient(src.URL, "1337x", "")
	for _, link := range []string{
		evil.URL + "/torrent/1/x/",
		"http://127.0.0.1:1/torrent/1/x/",
		"http://10.0.0.5/torrent/1/x/",
		"http://169.254.169.254/torrent/1/x/",
		"https://old-mirror.example/torrent/1/x/",
		src.URL + "/torrent/1/x/",
	} {
		got, err := c.resolveDetailLink(context.Background(), link)
		if err != nil || got != detailMagnet {
			t.Fatalf("%s: got %q err %v", link, got, err)
		}
	}
	if other.Load() != 0 {
		t.Fatalf("another host was asked %d times", other.Load())
	}
	for _, bad := range []string{"//evil.example/torrent/1", "file:///etc/passwd", "javascript:alert(1)", "relative/path"} {
		if _, err := c.resolveDetailLink(context.Background(), bad); err == nil {
			t.Fatalf("%q: no error", bad)
		}
	}
}

func TestDetailResolveRedirectElsewhereRefused(t *testing.T) {
	var other atomic.Int32
	evil := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		other.Add(1)
		_, _ = w.Write([]byte(detailMagnet))
	})
	src := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/torrent/1/", http.StatusFound)
	})
	_, err := siteClient(src.URL, "1337x", "").resolveDetailLink(context.Background(), src.URL+"/torrent/1/")
	if err == nil || other.Load() != 0 {
		t.Fatalf("err=%v other=%d", err, other.Load())
	}
}

func TestDetailResolveNoMagnetAndHugePage(t *testing.T) {
	src := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/torrent/huge/" {
			_, _ = w.Write([]byte(strings.Repeat("a", 17<<20) + detailMagnet))
			return
		}
		_, _ = w.Write([]byte("<html><body>gone</body></html>"))
	})
	c := siteClient(src.URL, "1337x", "")
	_, err := c.resolveDetailLink(context.Background(), src.URL+"/torrent/none/")
	wantKind(t, err, KindBroken)
	if !strings.Contains(err.Error(), "no magnet link") {
		t.Fatalf("message %q", err)
	}
	_, err = c.resolveDetailLink(context.Background(), src.URL+"/torrent/huge/")
	wantKind(t, err, KindBroken) // read stops at the 16 MiB cap
}

func TestDetailResolveBotCheckIsClear(t *testing.T) {
	src := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
	})
	_, err := siteClient(src.URL, "1337x", "").resolveDetailLink(context.Background(), src.URL+"/torrent/1/")
	wantKind(t, err, KindBlocked)
}

func TestDetailResolveTimeoutAndCancel(t *testing.T) {
	release := make(chan struct{})
	src := detailServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	c := New(Config{URL: src.URL, Format: "site", Site: "1337x", Protocol: "torrent", AllowLocal: true, Timeout: 300 * time.Millisecond})
	start := time.Now()
	if _, err := c.resolveDetailLink(context.Background(), src.URL+"/torrent/1/"); err == nil {
		t.Fatal("no error past the timeout")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.resolveDetailLink(ctx, src.URL+"/torrent/1/"); err == nil {
		t.Fatal("no error on a cancelled grab")
	}
}

// Other Sources keep the old path: no page fetch, and a plain link still grabs
// after its Source is removed.
func TestGrabLinkOtherSourcesUnchanged(t *testing.T) {
	ctx := context.Background()
	var hits atomic.Int32
	srv := detailServer(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	allow := true
	knaben, err := Add(ctx, st, v, Input{Name: "Knaben", Format: "site", Site: "knaben", URL: srv.URL, AllowLocal: &allow},
		domain.System, func(*sql.Tx, int64) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	link := srv.URL + "/torrent/1.torrent"
	if got, err := GrabLink(ctx, st, v, domain.Release{SourceID: knaben.ID, LinkRef: link}); err != nil || got != link {
		t.Fatalf("knaben: %q %v", got, err)
	}
	if got, err := GrabLink(ctx, st, v, domain.Release{SourceID: 987654, LinkRef: link}); err != nil || got != link {
		t.Fatalf("removed Source: %q %v", got, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("a page was fetched %d times", hits.Load())
	}
}
