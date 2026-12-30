package updates_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// ownFeed saves f as the person's own release feed.
func (w *world) ownFeed(t *testing.T, f *fakeFeed) {
	t.Helper()
	if err := w.e.SaveSetting(context.Background(), "update_check_url", f.srv.URL); err != nil {
		t.Fatal(err)
	}
}

// releaseHost answers the release links of a signed list from a test server.
type releaseHost struct{ srv *url.URL }

func (h releaseHost) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.Clone(r.Context())
	q.URL.Scheme, q.URL.Host, q.URL.Path = h.srv.Scheme, h.srv.Host, "/"+path.Base(r.URL.Path)
	return http.DefaultTransport.RoundTrip(q)
}

// slowHost holds every download until goOn closes.
type slowHost struct {
	releaseHost
	began chan struct{}
	goOn  chan struct{}
}

func (h slowHost) RoundTrip(r *http.Request) (*http.Response, error) {
	h.began <- struct{}{}
	<-h.goOn
	return h.releaseHost.RoundTrip(r)
}

// The notice comes from the person's own address, and the HolyArrs list is
// not asked at all.
func TestOwnFeedDecidesTheNotice(t *testing.T) {
	w, k, srv, pages := listWorld(t)
	ctx := context.Background()
	srv.set(k, 3, "v1.3.0", "")
	pages.set(k, 3, "v1.3.0", "")
	f := newFeed(t)
	f.body = `{"tag_name": "v1.2.0"}`
	w.ownFeed(t, f)
	if i := w.e.CheckUpdate(ctx); !i.Newer || i.Latest != "v1.2.0" || i.Problem != "" || i.Feed != f.srv.URL {
		t.Fatalf("own feed: %+v", i)
	}
	// Not answering is said, and the list never stands in for it.
	f.code = http.StatusInternalServerError
	if i := w.e.CheckUpdate(ctx); i.Latest != "v1.2.0" || i.Problem == "" {
		t.Fatalf("own feed down: %+v", i)
	}
	w.e.ResetUpdate(ctx)
	if i := w.e.CheckUpdate(ctx); i.Latest != "" || i.Newer || i.Problem == "" {
		t.Fatalf("own feed down from the start: %+v", i)
	}
	f.code = http.StatusNotFound
	if i := w.e.CheckUpdate(ctx); !i.NoRelease || i.Newer || i.Problem != "" {
		t.Fatalf("own feed with nothing published: %+v", i)
	}
	if srv.hits+pages.hits != 0 {
		t.Fatalf("the HolyArrs list was asked %d times", srv.hits+pages.hits)
	}
	// Emptied, the list decides again.
	if err := w.e.SaveSetting(ctx, "update_check_url", "  "); err != nil {
		t.Fatal(err)
	}
	if i := w.e.CheckUpdate(ctx); !i.Newer || i.Latest != "v1.3.0" {
		t.Fatalf("own feed removed: %+v", i)
	}
}

// Installing in the app still needs the signed list, and then only gets the
// version the person's own feed names.
func TestOwnFeedLimitsWhatInstalls(t *testing.T) {
	w, k, srv, _ := listWorld(t)
	v := newVolume(t)
	rel := newRelease(t, k, "program")
	n := 0
	in := v.installer(&n)
	in.Version, in.Keys = "v1.1.0", []updates.PublicKey{k.Pub}
	host, err := url.Parse(rel.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	in.Client = &http.Client{Transport: releaseHost{host}}
	w.e.Installer = in
	if !w.e.CanInstall() {
		t.Skip("this system cannot install updates in the app")
	}
	ctx := context.Background()
	if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
		t.Fatal(err)
	}
	file := rel.channel("").Files[updates.Platform()]
	files := fmt.Sprintf(`,"files":{%q:{"url":"https://github.com/HolyArrs/HolyArrs/releases/download/1.3.0/holyarrs","size":%d,"sha256":%q}}`, updates.Platform(), file.Size, file.SHA256)
	srv.set(k, 3, "v1.3.0", files)
	f := newFeed(t)
	f.body = `{"tag_name": "v1.2.0"}`
	w.ownFeed(t, f)

	if i := w.e.CheckUpdate(ctx); i.Latest != "v1.2.0" {
		t.Fatalf("own feed: %+v", i)
	}
	// The list is still kept, so a version withdrawn later is known.
	waitFor(t, "the kept list", func() bool { return v.exists("list.json") })
	if _, ready := in.Staged(); ready || rel.hits.Load() != 0 {
		t.Fatal("got a version ready that the own feed does not name")
	}
	f.code = http.StatusInternalServerError
	w.e.CheckUpdate(ctx)
	time.Sleep(50 * time.Millisecond)
	if _, ready := in.Staged(); ready || rel.hits.Load() != 0 {
		t.Fatal("got a version ready while the own feed is down")
	}
	f.code, f.body = http.StatusOK, "1.3.0\n"
	if i := w.e.CheckUpdate(ctx); i.Latest != "1.3.0" {
		t.Fatalf("own feed: %+v", i)
	}
	waitFor(t, "1.3.0 ready to install", func() bool { c, ready := in.Staged(); return ready && c.Version == "v1.3.0" })
	// It stays ready while the feed is down, not once the feed names another.
	f.code = http.StatusInternalServerError
	w.e.CheckUpdate(ctx)
	if _, ready := in.Staged(); !ready {
		t.Fatal("forgot the ready version while the own feed was down")
	}
	f.code, f.body = http.StatusOK, "1.2.0\n"
	w.e.CheckUpdate(ctx)
	if _, ready := in.Staged(); ready || in.Progress().Phase != updates.PhaseIdle {
		t.Fatalf("still offers a version the own feed no longer names: %+v", in.Progress())
	}
	// One the list got ready before the own feed was saved goes too.
	if err := w.e.SaveSetting(ctx, "update_check_url", ""); err != nil {
		t.Fatal(err)
	}
	w.e.CheckUpdate(ctx)
	waitFor(t, "1.3.0 ready again", func() bool { _, ready := in.Staged(); return ready })
	w.ownFeed(t, f)
	w.e.ResetUpdate(ctx)
	if _, ready := in.Staged(); ready {
		t.Fatal("still offers a version the new own feed has not named")
	}
	// So does one that was still downloading then.
	began, goOn := make(chan struct{}, 4), make(chan struct{})
	in.Client = &http.Client{Transport: slowHost{releaseHost{host}, began, goOn}}
	if err := w.e.SaveSetting(ctx, "update_check_url", ""); err != nil {
		t.Fatal(err)
	}
	w.e.CheckUpdate(ctx)
	<-began
	w.ownFeed(t, f)
	w.e.ResetUpdate(ctx)
	close(goOn)
	waitFor(t, "the download dropped", func() bool { return in.Progress().Phase == updates.PhaseIdle })
	if _, ready := in.Staged(); ready {
		t.Fatal("offers a version the new own feed has not named once its download is done")
	}
	// Unless it is offered again before the download is done.
	goOn = make(chan struct{})
	in.Client = &http.Client{Transport: slowHost{releaseHost{host}, began, goOn}}
	for len(began) > 0 {
		<-began
	}
	if err := w.e.SaveSetting(ctx, "update_check_url", ""); err != nil {
		t.Fatal(err)
	}
	w.e.CheckUpdate(ctx)
	<-began
	w.ownFeed(t, f)
	w.e.ResetUpdate(ctx)
	if err := w.e.SaveSetting(ctx, "update_check_url", ""); err != nil {
		t.Fatal(err)
	}
	w.e.CheckUpdate(ctx)
	time.Sleep(50 * time.Millisecond)
	close(goOn)
	waitFor(t, "1.3.0 ready after all", func() bool { _, ready := in.Staged(); return ready })
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never got %s", what)
}
