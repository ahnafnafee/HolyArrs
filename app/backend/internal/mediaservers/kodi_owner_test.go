package mediaservers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// #2535: Kodi has one profile and no accounts to pick, so the People picker
// lists it apart, with the profile's name, as the owner's.
func TestOwnerServers(t *testing.T) {
	ctx := context.Background()
	off := false
	for _, c := range []struct {
		name    string
		answers map[string]string
		enabled *bool
		want    string // account name; "" with wantErr
		wantErr bool
		none    bool
	}{
		{name: "profile name", answers: map[string]string{"Profiles.GetCurrentProfile": `{"id":1,"jsonrpc":"2.0","result":{"label":"Master user"}}`}, want: "Master user"},
		{name: "blank profile name falls back to the server", answers: map[string]string{"Profiles.GetCurrentProfile": `{"id":1,"jsonrpc":"2.0","result":{"label":"  "}}`}, want: "Kodi"},
		{name: "profiles refused shows why", answers: map[string]string{}, wantErr: true},
		{name: "turned off is not listed", answers: map[string]string{}, enabled: &off, none: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, l, m, _, _ := kodiWorld(t, c.answers)
			// A Jellyfin server is never an owner server.
			if _, err := Add(ctx, w.s, w.v, Input{Name: "Den", Kind: "jellyfin", URL: "http://127.0.0.1:1", Token: "k"}, domain.System); err != nil {
				t.Fatal(err)
			}
			if c.enabled != nil {
				if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: m.Name, Kind: "kodi", URL: m.URL, Enabled: c.enabled}, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			got, err := l.OwnerServers(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if c.none {
				if len(got) != 0 {
					t.Fatalf("listed: %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].ID != m.ID || got[0].Kind != "kodi" || got[0].Name != "Kodi" {
				t.Fatalf("got %+v", got)
			}
			if c.wantErr {
				if got[0].Error == "" || got[0].Account != "" {
					t.Fatalf("want an error: %+v", got[0])
				}
				return
			}
			if got[0].Account != c.want || got[0].Error != "" {
				t.Fatalf("account %q (err %q), want %q", got[0].Account, got[0].Error, c.want)
			}
		})
	}
}

// A Kodi box that never answers is given up on after ownerProfileWait, so
// the People picker is not held up.
func TestOwnerServersSlowKodi(t *testing.T) {
	ctx := context.Background()
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(stop)
	w := newWorld(t)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Off", Kind: "kodi", URL: srv.URL, Username: "kodi", Token: "pw"}, domain.System); err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	start := time.Now()
	got, err := l.OwnerServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > ownerProfileWait+2*time.Second {
		t.Fatalf("took %v", took)
	}
	if len(got) != 1 || got[0].Error == "" {
		t.Fatalf("got %+v", got)
	}
}
