package downloads

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// The setup wizard saves qBittorrent through the same route as Settings:
// an API key alone, a user name and password, and a switch either way all
// save, and an empty user name means the key is used.
func TestQbitSignInWayBothWays(t *testing.T) {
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
	str := func(x string) *string { return &x }
	fake := func(x string) string { return "lab-" + x }
	d, err := Add(ctx, s, v, Input{Name: "q", Adapter: "qbittorrent", URL: "http://10.0.0.9:8080", Secret: fake("k1")}, domain.System)
	if err != nil || d.Username != "" || d.SecretRef == nil {
		t.Fatalf("add with a key: %+v %v", d, err)
	}
	if d, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("admin"), Secret: fake("p1")}, domain.System); err != nil || d.Username != "admin" {
		t.Fatalf("to user and password: %+v %v", d, err)
	}
	// Back to a key without typing it: refused, so a password is never used as a key.
	if _, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("")}, domain.System); !errors.Is(err, ErrQbitKey) {
		t.Fatalf("to key without a key: %v", err)
	}
	if d, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str(""), Secret: fake("k2")}, domain.System); err != nil || d.Username != "" {
		t.Fatalf("back to a key: %+v %v", d, err)
	}
	// Clearing the key and the user name on purpose leaves no sign-in.
	if d, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str(""), ClearSecret: true}, domain.System); err != nil || d.Username != "" || d.SecretRef != nil {
		t.Fatalf("to no sign-in: %+v %v", d, err)
	}
}

// qBittorrent can trust an address and ask it for no sign-in (Bypass
// authentication for clients in whitelisted IP subnets, or on localhost),
// so it saves with no key and no user name, and the engine then sends none.
func TestQbitNoSignIn(t *testing.T) {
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
	if err != nil || d.Username != "" || d.SecretRef != nil {
		t.Fatalf("add with no sign-in: %+v %v", d, err)
	}
	e, err := (&Manager{}).engineWith(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if q, ok := e.(*Qbittorrent); !ok || q.key != "" || q.user != "" {
		t.Fatalf("engine signs in: %+v", e)
	}
	// A user name still needs its password, on add and when clearing it.
	str := func(x string) *string { return &x }
	if _, err = Add(ctx, s, v, Input{Name: "q2", Adapter: "qbittorrent", URL: "http://gluetun:8080", Username: str("admin")}, domain.System); !errors.Is(err, ErrQbitPass) {
		t.Fatalf("add a user name alone: %v", err)
	}
	if d, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("admin"), Secret: "lab-p1"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err = Change(ctx, s, v, d.ID, Input{Name: "q", Username: str("admin"), ClearSecret: true}, domain.System); !errors.Is(err, ErrQbitPass) {
		t.Fatalf("clear the password but keep the user name: %v", err)
	}
}
