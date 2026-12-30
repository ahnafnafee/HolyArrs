package updates

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestUpdateDoesNotBlockDuringHTTPCheck(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/HolyArrs/HolyArrs/releases/tag/v9.9.9"}`))
	}))
	defer srv.Close()

	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	c := &Checker{
		Store:       st,
		Version:     "v1.0.0",
		ReleaseFeed: srv.URL,
		Client:      srv.Client(),
	}
	_ = c.saveSetting(context.Background(), settingUpdateLocal, "true")
	_ = c.saveSetting(context.Background(), settingUpdateURL, srv.URL)
	done := make(chan UpdateInfo, 1)
	go func() {
		done <- c.CheckUpdate(context.Background())
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("CheckUpdate never hit test server")
	}

	// Update() must return immediately even while the HTTP check is blocked.
	got := make(chan UpdateInfo, 1)
	go func() {
		got <- c.Update(context.Background())
	}()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("Update() blocked behind in-flight CheckUpdate HTTP request")
	}
	close(release)
	res := <-done
	if !res.Newer || res.Latest != "v9.9.9" {
		t.Fatalf("CheckUpdate = %+v, want Newer=true Latest=v9.9.9", res)
	}
}
