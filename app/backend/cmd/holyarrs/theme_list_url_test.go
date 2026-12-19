package main

import (
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// Every add-on list is read from api.holyarrs.com/addons/<kind>/ by
// default, as a folder, so the files resolve under it. No other host.
func TestDefaultAddonURLs(t *testing.T) {
	cases := map[string]map[string]string{
		defaultThemeListURL: {
			"themes.json":                  "https://api.holyarrs.com/addons/themes/themes.json",
			"stats.json":                   "https://api.holyarrs.com/addons/themes/stats.json",
			"themes/ocean-1.0.0.holytheme": "https://api.holyarrs.com/addons/themes/themes/ocean-1.0.0.holytheme",
		},
		defaultPluginListURL: {
			"plugins.json":                  "https://api.holyarrs.com/addons/plugins/plugins.json",
			"plugins-linux-arm64.json":      "https://api.holyarrs.com/addons/plugins/plugins-linux-arm64.json",
			"blocklist.json":                "https://api.holyarrs.com/addons/plugins/blocklist.json",
			"plugins/x/1.0.0/manifest.json": "https://api.holyarrs.com/addons/plugins/plugins/x/1.0.0/manifest.json",
			"images/x/icon-128.webp":        "https://api.holyarrs.com/addons/plugins/images/x/icon-128.webp",
		},
	}
	for baseURL, files := range cases {
		base, err := url.Parse(baseURL)
		if err != nil || base.Scheme != "https" || base.Host != "api.holyarrs.com" {
			t.Fatalf("add-on address %q", baseURL)
		}
		for rel, want := range files {
			if u, _ := base.Parse(rel); u.String() != want {
				t.Errorf("%s -> %s, want %s", rel, u, want)
			}
		}
	}
	if cards.DefaultListURL != "https://api.holyarrs.com/addons/indexers/indexers.json" {
		t.Errorf("card list %q", cards.DefaultListURL)
	}
}

// The default theme list serves .holytheme packs; a set list address is
// used as it is, with .theme packs.
func TestThemePackEnding(t *testing.T) {
	if p := newThemePacks(config{ThemeListURL: defaultThemeListURL, ConfigDir: t.TempDir()}, nil, new(accounts.Auth)); p.PackExt != ".holytheme" {
		t.Fatalf("default: %q", p.PackExt)
	}
	if p := newThemePacks(config{ThemeListURL: "https://lab.example/", ConfigDir: t.TempDir()}, nil, new(accounts.Auth)); p.PackExt != "" {
		t.Fatalf("set address: %q", p.PackExt)
	}
}

// The default theme address without its trailing slash or with an
// upper-case host still serves .holytheme packs.
func TestThemePackEndingNormalised(t *testing.T) {
	for _, u := range []string{"https://api.holyarrs.com/addons/themes", "https://API.holyarrs.com/addons/themes/"} {
		if p := newThemePacks(config{ThemeListURL: u, ConfigDir: t.TempDir()}, nil, new(accounts.Auth)); p.PackExt != ".holytheme" {
			t.Errorf("%s: %q", u, p.PackExt)
		}
	}
}
