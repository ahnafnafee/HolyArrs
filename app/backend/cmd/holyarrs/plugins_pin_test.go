package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// The first pinned key must be the one the publish job checks lists with.
func TestPluginKeyMatchesPublishKey(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "release", "plugins", "keys", "main.pub"))
	if err != nil {
		t.Skip("deploy/release/plugins not in this checkout")
	}
	pluginKeys := plugins.PinnedKeyStrings()
	if len(pluginKeys) == 0 || pluginKeys[0] != strings.TrimSpace(string(b)) {
		t.Fatalf("pinned keys %v do not match keys/main.pub", pluginKeys)
	}
}

// The first pinned theme key must be the one in deploy/release/themes/keys.
func TestThemeKeyMatchesPublishKey(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "release", "themes", "keys", "main.pub"))
	if err != nil {
		t.Skip("deploy/release/themes not in this checkout")
	}
	keys := plugins.PinnedThemeKeyStrings()
	if len(keys) == 0 || keys[0] != strings.TrimSpace(string(b)) {
		t.Fatalf("pinned theme keys %v do not match themes/keys/main.pub", keys)
	}
}
