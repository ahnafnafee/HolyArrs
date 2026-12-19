package main

import "testing"

func TestSameListURL(t *testing.T) {
	const def = "https://api.holyarrs.com/addons/plugins/"
	for u, want := range map[string]bool{
		def: true,
		"https://api.holyarrs.com/addons/plugins":    true,
		"https://API.holyarrs.com/addons/plugins/":   true,
		" https://api.holyarrs.com/addons/plugins/ ": true,
		"https://api.holyarrs.com/addons/themes/":    false,
		"https://mirror.example/addons/plugins/":     false,
		"http://api.holyarrs.com/addons/plugins/":    false,
	} {
		if got := sameListURL(u, def); got != want {
			t.Errorf("sameListURL(%q) = %v, want %v", u, got, want)
		}
	}
}
