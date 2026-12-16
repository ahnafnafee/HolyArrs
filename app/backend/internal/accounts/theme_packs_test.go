package accounts

import (
	"encoding/json"
	"strings"
	"testing"
)

// An installed theme pack is listed with its asset base, can be picked,
// wins over a plugin theme with the same id, and the pick falls back once
// the pack is removed.
func TestThemePackListAndPick(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	b, _ := json.Marshal(map[string]any{"id": "lagoon", "name": "Lagoon", "light": map[string]any{"bg": "#e0f8ff", "text": "#002030"}})
	lagoon, _, err := CheckTheme(b)
	if err != nil {
		t.Fatal(err)
	}
	packs := []PackTheme{{ID: "lagoon", Version: "1.0.0", Source: "repo", AssetBase: "/api/v1/public/theme-assets/lagoon/1.0.0/", Assets: []string{"assets/light.webp"}, Theme: lagoon}}
	f.a.SetThemePacks(func() []PackTheme { return packs })
	f.a.SetPluginThemes(func() []PluginTheme { return []PluginTheme{{Plugin: "sea", PluginName: "Sea", Theme: lagoon}} })

	_, out := own.do(t, f, "GET", "/api/v1/my/themes", "")
	if !strings.Contains(out, `"packs":[{"id":"lagoon","version":"1.0.0","source":"repo","asset_base":"/api/v1/public/theme-assets/lagoon/1.0.0/"`) {
		t.Fatalf("packs not listed: %s", out)
	}
	if !strings.Contains(out, `"plugins":[]`) {
		t.Fatalf("plugin theme with the pack's id still listed: %s", out)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/my/theme", `{"id":"lagoon","mode":"light"}`); resp.StatusCode != 200 || !strings.Contains(out, `"theme":{`) {
		t.Fatalf("pick: %d %s", resp.StatusCode, out)
	}
	packs = nil
	if _, out := own.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"holyarrs"`) {
		t.Fatalf("after remove: %s", out)
	}
	if resp, _ := own.do(t, f, "PUT", "/api/v1/my/theme", `{"id":"lagoon"}`); resp.StatusCode != 400 {
		t.Fatalf("pick of a removed pack: %d", resp.StatusCode)
	}
}

// A theme pack set as the server default reaches the signed-out pages with
// its file; a built-in default sends no file.
func TestSignedOutStateCarriesDefaultPack(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	b, _ := json.Marshal(map[string]any{"id": "lagoon", "name": "Lagoon", "light": map[string]any{"bg": "#e0f8ff", "text": "#002030"}})
	lagoon, _, err := CheckTheme(b)
	if err != nil {
		t.Fatal(err)
	}
	f.a.SetThemePacks(func() []PackTheme {
		return []PackTheme{{ID: "lagoon", Version: "1.0.0", Source: "repo", AssetBase: "/api/v1/public/theme-assets/lagoon/1.0.0/", Theme: lagoon}}
	})
	state := func() string {
		_, out := call(t, client(t), "GET", f.srv.URL+"/api/v1/auth/state", "", nil)
		return out
	}
	if out := state(); strings.Contains(out, `"theme_file"`) {
		t.Fatalf("built-in default sent a file: %s", out)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"lagoon","mode":"dark"}`); resp.StatusCode != 200 {
		t.Fatalf("owner default: %d %s", resp.StatusCode, out)
	}
	out := state()
	if !strings.Contains(out, `"theme":{"id":"lagoon","mode":"dark"`) || !strings.Contains(out, `"theme_file":{`) || !strings.Contains(out, `"id":"lagoon","name":"Lagoon"`) || !strings.Contains(out, `"#e0f8ff"`) {
		t.Fatalf("signed-out state lacks the pack: %s", out)
	}
	// The pack removed: the default falls back to HolyArrs, with no file.
	f.a.SetThemePacks(func() []PackTheme { return nil })
	if out := state(); strings.Contains(out, `"theme_file"`) || !strings.Contains(out, `"theme":{"id":"holyarrs"`) {
		t.Fatalf("removed pack still sent: %s", out)
	}
}
