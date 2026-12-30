package updates_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// holdFirst holds the first request until goOn closes.
type holdFirst struct{ began, goOn chan struct{} }

func (h holdFirst) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case h.began <- struct{}{}:
		<-h.goOn
	default:
	}
	return http.DefaultTransport.RoundTrip(r)
}

// A version the HolyArrs list offers is not got ready when the person saves
// their own release address while that check still runs.
func TestOwnFeedSavedDuringCheck(t *testing.T) {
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
	srv.set(k, 3, "v1.3.0", fmt.Sprintf(`,"files":{%q:{"url":"https://github.com/HolyArrs/HolyArrs/releases/download/1.3.0/holyarrs","size":%d,"sha256":%q}}`, updates.Platform(), file.Size, file.SHA256))
	f := newFeed(t)
	f.body = `{"tag_name": "v1.2.0"}`
	h := holdFirst{make(chan struct{}), make(chan struct{})}
	w.e.Client = &http.Client{Transport: h}
	checked, reset := make(chan struct{}), make(chan struct{})
	go func() { w.e.CheckUpdate(ctx); close(checked) }()
	<-h.began
	w.ownFeed(t, f)
	go func() { w.e.ResetUpdate(ctx); close(reset) }()
	time.Sleep(300 * time.Millisecond)
	close(h.goOn)
	<-checked
	<-reset
	time.Sleep(time.Second)
	_, ready := in.Staged()
	if ready {
		t.Fatal("a version the own address never named is ready to install")
	}
}
