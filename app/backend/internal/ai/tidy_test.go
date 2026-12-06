package ai

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Tidy without a keep list must stay strict, for every tool that does not
// name one.
func TestTidyStillDropsAndCuts(t *testing.T) {
	out, _ := Tidy(map[string]any{
		"trailer": "https://example.com/t",
		"mp4_url": "https://example.com/m",
		"note":    "ok",
	}, 0).(map[string]any)
	if _, has := out["trailer"]; has {
		t.Fatalf("trailer key must still be dropped: %v", out)
	}
	if _, has := out["mp4_url"]; has {
		t.Fatalf("mp4_url key must still be dropped: %v", out)
	}
	if out["note"] != "ok" {
		t.Fatalf("note: %v", out)
	}
	long := strings.Repeat("a", TextMax*2)
	if s, _ := Tidy(long, 0).(string); utf8.RuneCountInString(s) > TextMax+1 {
		t.Fatalf("long string must still be cut at TextMax, got %d characters", utf8.RuneCountInString(s))
	}
	many := make([]any, 0, listMax*2)
	for i := 0; i < listMax*2; i++ {
		many = append(many, i)
	}
	if l, _ := Tidy(many, 0).([]any); len(l) != listMax {
		t.Fatalf("long list must still be cut at listMax, got %d", len(l))
	}
}

// A keep list loosens only the keys it names: kept text gets the generous
// cap and kept lists no cap, but drop words are still dropped inside a
// kept subtree and non-kept text is still cut at TextMax.
func TestTidyKeepOnlyLoosensKeptKeys(t *testing.T) {
	keep := map[string]bool{"trailers": true, "url": true}
	long := strings.Repeat("a", TextMax*2)
	out, _ := tidyKeep(map[string]any{
		"trailers": []any{map[string]any{"url": long, "poster": "https://example.com/p"}},
		"note":     long,
	}, 0, listMax, keep, false).(map[string]any)
	l, _ := out["trailers"].([]any)
	entry, _ := l[0].(map[string]any)
	if u, _ := entry["url"].(string); u != long {
		t.Fatalf("kept url must not be cut: got %d characters, want %d", len(u), len(long))
	}
	if _, has := entry["poster"]; has {
		t.Fatalf("poster must still be dropped inside a kept subtree: %v", entry)
	}
	if s, _ := out["note"].(string); utf8.RuneCountInString(s) > TextMax+1 {
		t.Fatalf("a non-kept string must still be cut at TextMax, got %d characters", utf8.RuneCountInString(s))
	}
}
