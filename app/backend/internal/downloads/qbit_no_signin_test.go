package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// A qBittorrent saved with no sign-in that does ask for one says so in
// plain words, not "key or password refused"; one that trusts the address
// works with no sign-in at all.
func TestQbitNoSignInAsked(t *testing.T) {
	t.Parallel()
	asks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer asks.Close()
	trusts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("v5.1.2"))
	}))
	defer trusts.Close()
	ctx := context.Background()

	_, err := NewQbittorrentLogin(asks.URL, "", "", asks.Client()).Health(ctx)
	if !errors.Is(err, ErrQbitSignInNeeded) || !errors.Is(err, ErrAuth) {
		t.Fatalf("no sign-in against a client that asks: %v", err)
	}
	cause, text := explainDownloader(err, asks.URL, true)
	if cause != doctor.Auth || !strings.Contains(text, "asks for a sign-in") || strings.Contains(text, "refused") {
		t.Fatalf("Test line: %v %q", cause, text)
	}
	if _, err := NewQbittorrentLogin(trusts.URL, "", "", trusts.Client()).Health(ctx); err != nil {
		t.Fatalf("no sign-in against a client that trusts us: %v", err)
	}
	// A key or a password that is turned down keeps its own message.
	if _, err := NewQbittorrentLogin(asks.URL, "admin", "wrong", asks.Client()).Health(ctx); errors.Is(err, ErrQbitSignInNeeded) {
		t.Fatalf("password refused reads as no sign-in: %v", err)
	}
}

// Adding a user name to a qBittorrent saved with no sign-in, without its
// password, says the password is missing (not "switching between a key
// and a user name").
func TestQbitNoSignInThenUserAlone(t *testing.T) {
	ctx := context.Background()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	v, err := secrets.Open(ctx, s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Add(ctx, s, v, Input{Name: "q", Adapter: "qbittorrent", URL: "http://gluetun:8080"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	str := func(x string) *string { return &x }
	if _, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("admin")}, domain.System); !errors.Is(err, ErrQbitPass) {
		t.Fatalf("user name alone on a no-sign-in qBittorrent: %v", err)
	}
	if d, err = Change(ctx, s, v, d.ID, Input{Name: "q", Secret: "lab-key"}, domain.System); err != nil || d.SecretRef == nil {
		t.Fatalf("no sign-in to a key: %+v %v", d, err)
	}
	// Key to user name without the new password is still the switching rule.
	if _, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("admin")}, domain.System); !errors.Is(err, ErrQbitKey) {
		t.Fatalf("key to user name with no password: %v", err)
	}
}
