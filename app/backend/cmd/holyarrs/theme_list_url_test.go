package main

import (
	"net/url"
	"testing"
)

// The theme list is read from themes.holyarrs.com as a folder, so
// themes.json, stats.json and the packs resolve under its root.
func TestDefaultThemeListURL(t *testing.T) {
	base, err := url.Parse(defaultThemeListURL)
	if err != nil || base.Scheme != "https" || base.Host != "themes.holyarrs.com" || base.Path != "/" {
		t.Fatalf("theme list address %q", defaultThemeListURL)
	}
	for rel, want := range map[string]string{
		"themes.json":              "https://themes.holyarrs.com/themes.json",
		"stats.json":               "https://themes.holyarrs.com/stats.json",
		"themes/ocean-1.0.0.theme": "https://themes.holyarrs.com/themes/ocean-1.0.0.theme",
	} {
		if u, _ := base.Parse(rel); u.String() != want {
			t.Errorf("%s -> %s, want %s", rel, u, want)
		}
	}
}
