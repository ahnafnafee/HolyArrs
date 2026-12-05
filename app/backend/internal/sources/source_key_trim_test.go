package sources

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestKeyTrim_SavedTrimmed(t *testing.T) {
	ctx := context.Background()
	s, v := openVault(t)
	by := domain.System
	for _, tc := range []struct{ name, typed string }{
		{"trailing space", "abc123 "},
		{"leading space", " abc123"},
		{"newline and tab", "\tabc123\n"},
	} {
		src, err := Add(ctx, s, v, Input{Name: tc.name, Format: "newznab", Protocol: "usenet", URL: "http://idx.example/api", APIKey: tc.typed}, by)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got, _ := v.Get(ctx, *src.SecretRef); got != "abc123" {
			t.Fatalf("%s: stored %q", tc.name, got)
		}
		if _, err := Change(ctx, s, v, src.ID, Input{Name: tc.name, APIKey: tc.typed + " "}, by); err != nil {
			t.Fatalf("%s: change: %v", tc.name, err)
		}
		_ = database.Get(ctx, s.Read(), "sources", src.ID, &src)
		if got, _ := v.Get(ctx, *src.SecretRef); got != "abc123" {
			t.Fatalf("%s: changed to %q", tc.name, got)
		}
	}
}

// A key stored by an older version with whitespace around it reads clean, and a link
// hidden with its marker reveals with the trimmed key.
func TestKeyTrim_StoredPaddedKeyReadTrimmed(t *testing.T) {
	ctx := context.Background()
	s, v := openVault(t)
	src, err := Add(ctx, s, v, Input{Name: "Old", Format: "newznab", Protocol: "usenet", URL: "http://idx.example/api", APIKey: "abc123"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set(ctx, *src.SecretRef, "abc123 "); err != nil {
		t.Fatal(err)
	}
	cfg, err := ConfigFor(ctx, src, v)
	if err != nil || cfg.APIKey != "abc123" {
		t.Fatalf("read %q %v", cfg.APIKey, err)
	}
	keys := secretValues(cfg)
	link := "http://idx.example/getnzb/9?r=abc123"
	hid := cleanLink(link, keys)
	back, err := revealLink(hid, keys)
	if err != nil || back != link {
		t.Fatalf("hidden %q back %q %v", hid, back, err)
	}
	// A link hidden while the key was still padded, in each spelling the
	// indexer may echo, reveals with the trimmed key.
	padded := secretValues(Config{Format: "newznab", APIKey: "abc123 "})
	for _, echo := range []string{"r=abc123 ", "r=abc123%20", "r=abc123+"} {
		hid := cleanLink("http://idx.example/getnzb/9?"+echo, padded)
		back, err := revealLink(hid, keys)
		if err != nil || back != link {
			t.Fatalf("%q: hidden %q back %q %v", echo, hid, back, err)
		}
	}
}
