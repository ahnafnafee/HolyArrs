package downloads

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func trimRig(t *testing.T) (*database.Store, *secrets.Vault) {
	t.Helper()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	v, err := secrets.Open(context.Background(), s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return s, v
}

func storedSecret(t *testing.T, v *secrets.Vault, d domain.Downloader) string {
	t.Helper()
	if d.SecretRef == nil {
		t.Fatal("no secret stored")
	}
	got, err := v.Get(context.Background(), *d.SecretRef)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A key is trimmed on save for the adapters that hold a key, and a password
// is kept byte for byte.
func TestDownloaderSecretTrimPerAdapter(t *testing.T) {
	ctx := context.Background()
	s, v := trimRig(t)
	for _, c := range []struct{ adapter, url, in, want string }{
		{"sabnzbd", "http://10.0.0.7:8080", " k\t", "k"},
		{"aria2", "http://10.0.0.8:6800", "\n tok ", "tok"},
		{"transmission", "http://10.0.0.9:9091", " pw ", " pw "},
		{"nzbget", "http://10.0.0.10:6789", " pw ", " pw "},
	} {
		in := Input{Name: c.adapter, Adapter: c.adapter, URL: c.url, Secret: c.in}
		d, err := Add(ctx, s, v, in, domain.System)
		if err != nil {
			t.Fatal(c.adapter, err)
		}
		if got := storedSecret(t, v, d); got != c.want {
			t.Errorf("Add %s: stored %q, want %q", c.adapter, got, c.want)
		}
		in.Secret = c.in + " "
		d, err = Change(ctx, s, v, d.ID, in, domain.System)
		if err != nil {
			t.Fatal(c.adapter, err)
		}
		want := c.want
		if c.want == c.in {
			want = c.in + " "
		}
		if got := storedSecret(t, v, d); got != want {
			t.Errorf("Change %s: stored %q, want %q", c.adapter, got, want)
		}
	}
}

// A SABnzbd key of only whitespace is no key.
func TestDownloaderBlankKeyNeeded(t *testing.T) {
	ctx := context.Background()
	s, v := trimRig(t)
	_, err := Add(ctx, s, v, Input{Name: "s", Adapter: "sabnzbd", URL: "http://10.0.0.7:8080", Secret: "  "}, domain.System)
	if !errors.Is(err, ErrKeyNeed) {
		t.Fatal(err)
	}
}

// A key stored with whitespace is trimmed when the client is built.
func TestStoredPaddedKeyReadTrimmed(t *testing.T) {
	if got := NewSabnzbd("http://x", " k ", nil).key; got != "k" {
		t.Fatalf("sabnzbd key %q", got)
	}
	if got := NewAria2("http://x", " t ", nil).secret; got != "t" {
		t.Fatalf("aria2 secret %q", got)
	}
}
