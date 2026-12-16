package accounts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The engine blocks are cleaned the same way the web app does
// (lib/accounts/theme-engine.test.ts): good values kept, bad ones dropped,
// numbers clamped, only light and dark overrides of the overridable blocks.
func TestCheckThemeEngineBlocks(t *testing.T) {
	var raw map[string]any
	b, _ := json.Marshal(builtIn[0])
	_ = json.Unmarshal(b, &raw)
	raw["id"] = "mine"
	raw["surface"] = map[string]any{"bar": 400.0, "sidebar": -3.0, "veil": "sometimes", "shadow": "red; x", "sheen": 9.0, "floatingBars": "yes", "extra": 1.0}
	raw["backdrop"] = map[string]any{
		"dark":  map[string]any{"image": "bg/dark.webp", "video": "../up.mp4", "card": "a/b/c.webp", "phoneImage": "x.exe", "anchor": "50% 50%", "wash": 40.0},
		"light": map[string]any{"image": "https://evil.example/x.webp", "video": "light.webm"},
	}
	raw["particles"] = map[string]any{"sprites": "fish/", "pace": 9.0, "drawMode": "dark"}
	raw["displayFont"] = map[string]any{"file": "fonts/x.woff2", "family": "My <Font>", "widthEm": 0.55}
	raw["sound"] = map[string]any{"ambient": "rain.mp3", "volume": 0.5}
	raw["overrides"] = map[string]any{"light": map[string]any{"surface": map[string]any{"sheen": 50.0}, "backdrop": map[string]any{"image": "x.webp"}}, "sepia": map[string]any{"surface": map[string]any{"bar": 1.0}}}
	in, _ := json.Marshal(raw)
	th, _, err := CheckTheme(in)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"surface":     map[string]any{"bar": 100.0, "sidebar": 0.0, "sheen": 9.0},
		"backdrop":    map[string]any{"dark": map[string]any{"image": "bg/dark.webp", "anchor": "50% 50%", "wash": 40.0}, "light": map[string]any{"video": "light.webm"}},
		"particles":   map[string]any{"sprites": "fish/", "pace": 3.0, "drawMode": "dark"},
		"displayFont": map[string]any{"file": "fonts/x.woff2", "family": "My Font", "widthEm": 0.55},
		"sound":       map[string]any{"volume": 0.5},
		"overrides":   map[string]any{"light": map[string]any{"surface": map[string]any{"sheen": 50.0}}},
	}
	got := map[string]any{"surface": th.Surface, "backdrop": th.Backdrop, "particles": th.Particles, "displayFont": th.DisplayFont, "sound": th.Sound, "overrides": th.Overrides}
	for k, w := range want {
		g, _ := json.Marshal(got[k])
		e, _ := json.Marshal(w)
		if string(g) != string(e) {
			t.Errorf("%s: got %s, want %s", k, g, e)
		}
	}
	out, _ := json.Marshal(th)
	if strings.Contains(string(out), "evil") {
		t.Error("an outside address survived the check")
	}
}

// The hat pictures are kept like any other asset, and a copy keeps the pack it takes them from.
func TestCheckThemeHatAndCopy(t *testing.T) {
	var raw map[string]any
	b, _ := json.Marshal(builtIn[0])
	_ = json.Unmarshal(b, &raw)
	raw["id"], raw["from"] = "mine", "christmas"
	raw["decor"] = map[string]any{"hat": "hat.webp", "hatStill": "../hat.webp"}
	in, _ := json.Marshal(raw)
	th, _, err := CheckTheme(in)
	if err != nil {
		t.Fatal(err)
	}
	if th.From != "christmas" || th.Decor["hat"] != "hat.webp" || th.Decor["hatStill"] != nil {
		t.Fatalf("from %q decor %v", th.From, th.Decor)
	}
	raw["from"] = "../x"
	in, _ = json.Marshal(raw)
	if th, _, _ = CheckTheme(in); th.From != "" {
		t.Fatalf("bad from kept: %q", th.From)
	}
}

func TestThemeAssetOK(t *testing.T) {
	for p, ok := range map[string]bool{
		"dark.webp": true, "fish/clownfish.webp": true, "fonts/vt.woff2": false,
		"../dark.webp": false, "/dark.webp": false, "a/b/dark.webp": false, "Dark.webp": false, "dark.svg": false, "": false,
	} {
		if ThemeAssetOK(p, "image") != ok {
			t.Errorf("%q: want %v", p, ok)
		}
	}
	if !ThemeAssetOK("fonts/vt.woff2", "font") || ThemeAssetOK("a.mp4", "audio") {
		t.Error("asset kinds mixed up")
	}
}

// Only HolyArrs is built in; the web app keeps the same list. Retro, Matrix,
// Glass, Christmas and Ocean come from the theme list as packs.
func TestBuiltInThemeEngineBlocks(t *testing.T) {
	ids := make([]string, 0, len(builtIn))
	for _, th := range builtIn {
		ids = append(ids, th.ID)
	}
	if !reflect.DeepEqual(ids, builtInIDs) || !reflect.DeepEqual(ids, []string{"holyarrs"}) {
		t.Fatalf("built-ins %v, list %v", ids, builtInIDs)
	}
	for _, id := range []string{"retro", "matrix", "glass", "christmas", "ocean"} {
		if _, ok := BuiltInTheme(id); ok {
			t.Errorf("%s is still built in", id)
		}
	}
}
