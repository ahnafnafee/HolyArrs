package main

import (
	"strings"
	"testing"
)

// Language files come from api.holyarrs.com/addons/languages/ by default,
// with no other host; a set plugin list address keeps serving them itself.
func TestLanguageListDefault(t *testing.T) {
	if defaultLanguageListURL != "https://api.holyarrs.com/addons/languages/" {
		t.Fatalf("default language address %q", defaultLanguageListURL)
	}
	l := newLanguages(config{PluginListURL: defaultPluginListURL, ConfigDir: t.TempDir()}, nil, nil)
	if l.ListURL != defaultLanguageListURL {
		t.Fatalf("default: ListURL %q", l.ListURL)
	}
	l = newLanguages(config{PluginListURL: "https://lab.example/", ConfigDir: t.TempDir()}, nil, nil)
	if l.ListURL != "" {
		t.Fatalf("set plugin address: ListURL %q", l.ListURL)
	}
}

// The default plugin address written without its trailing slash still
// counts as the default.
func TestLanguageListDefaultNoSlash(t *testing.T) {
	l := newLanguages(config{PluginListURL: strings.TrimSuffix(defaultPluginListURL, "/"), ConfigDir: t.TempDir()}, nil, nil)
	if l.ListURL != defaultLanguageListURL {
		t.Fatalf("ListURL %q", l.ListURL)
	}
}
