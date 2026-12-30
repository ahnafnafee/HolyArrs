package accounts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The server and the web app read the same schema and built-in themes.
func TestThemeFilesMatchWebApp(t *testing.T) {
	web := filepath.Join("..", "..", "..", "frontend", "src", "lib", "accounts", "themes")
	ents, err := themeFiles.ReadDir("themes")
	if err != nil {
		t.Fatal(err)
	}
	webEnts, err := os.ReadDir(web)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != len(webEnts) || len(ents) != len(builtInIDs)+1 {
		t.Fatalf("theme files: server %d, web app %d, want %d", len(ents), len(webEnts), len(builtInIDs)+1)
	}
	for _, e := range ents {
		ours, _ := themeFiles.ReadFile("themes/" + e.Name())
		theirs, err := os.ReadFile(filepath.Join(web, e.Name()))
		if err != nil || !bytes.Equal(bytes.ReplaceAll(ours, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(theirs, []byte("\r\n"), []byte("\n"))) {
			t.Errorf("%s differs from the web app's copy", e.Name())
		}
	}
}

func TestBuiltInThemesAreClean(t *testing.T) {
	if len(builtIn) != 1 || builtIn[0].ID != "holyarrs" {
		t.Fatalf("built-ins: %d, first %q", len(builtIn), builtIn[0].ID)
	}
	for _, th := range builtIn {
		b, _ := json.Marshal(th)
		got, nudged, err := CheckTheme(b)
		if err != nil || len(nudged) != 0 {
			t.Fatalf("%s: %v %v", th.ID, err, nudged)
		}
		g, _ := json.Marshal(got)
		if !bytes.Equal(g, b) {
			t.Errorf("%s changed when checked:\n%s\n%s", th.ID, g, b)
		}
	}
}

func TestParseColour(t *testing.T) {
	for in, want := range map[string]string{
		"#ABC": "#aabbcc", "rgb(0 0 0 / 8%)": "rgb(0 0 0 / 8%)", "rgba(255, 0, 0, 0.5)": "rgb(255 0 0 / 50%)",
		"hsl(120deg 100% 25%)": "#008000", "#ff000080": "rgb(255 0 0 / 50%)",
	} {
		c, ok := parseColour(in)
		if !ok || formatColour(c) != want {
			t.Errorf("%q: %v %q, want %q", in, ok, formatColour(c), want)
		}
	}
	for _, bad := range []string{"red", "var(--x)", "url(http://x)", "rgb(calc(1) 0 0)", "expression(alert(1))", "#12", "rgb(0 0)",
		"#ff0000;}body{", "rgb(0 0 0);background:url(x)", strings.Repeat("#", 60), "</style><script>"} {
		if _, ok := parseColour(bad); ok {
			t.Errorf("%q was read as a colour", bad)
		}
	}
}

func TestCheckThemeHostileInput(t *testing.T) {
	dark, _ := json.Marshal(builtIn[0].Dark)
	in := `{"id":"Mine","name":"  My <b>theme</b>‮ ","css":"body{}","extra":{"a":1},
		"dark":` + strings.Replace(string(dark), `"bg":"#0b0b0c"`, `"bg":"url(javascript:alert(1))","hack":"#fff"`, 1) + `,
		"type":{"weight":5000,"tracking":"wide","display":"comic","uppercase":"yes"},
		"shape":{"radius":-4,"border":9,"shadow":"huge"},"effects":{"glass":1,"pattern":"<x>"}}`
	th, nudged, err := CheckTheme([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if th.ID != "mine" || th.Name != "My btheme/b" || th.Light != nil || th.Dark["bg"] != "#0b0b0c" || th.Dark["hack"] != "" {
		t.Fatalf("cleaned: %+v", th)
	}
	if len(nudged) != 1 || nudged[0] != (ThemeNudge{"dark", "bg", "url(javascript:alert(1))", "#0b0b0c"}) {
		t.Fatalf("nudged: %+v", nudged)
	}
	if th.Type.Weight != 900 || th.Type.Tracking != 0 || th.Type.Display != "geist" || th.Type.Uppercase {
		t.Fatalf("type: %+v", th.Type)
	}
	if th.Shape != (themeShape{0, 2, "soft", "modern"}) || th.Effects.Glass || th.Effects.Pattern != "none" {
		t.Fatalf("shape/effects: %+v %+v", th.Shape, th.Effects)
	}
	out, _ := json.Marshal(th)
	for _, w := range []string{"css", "extra", "hack", "javascript", "<"} {
		if bytes.Contains(out, []byte(w)) {
			t.Errorf("kept %q: %s", w, out)
		}
	}

	for name, bad := range map[string]string{
		"too big":    `{"id":"x","name":"x","light":{},"pad":"` + strings.Repeat("a", 9000) + `"}`,
		"not json":   `not json`,
		"array":      `[1,2]`,
		"null":       `null`,
		"bad id":     `{"id":"../x","name":"x","light":{}}`,
		"no name":    `{"id":"x","name":"\u0007","light":{}}`,
		"no colours": `{"id":"x","name":"x","light":"#fff"}`,
		"id type":    `{"id":7,"name":"x","light":{}}`,
	} {
		if _, _, err := CheckTheme([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The maker's GitHub name is a name only: an address or markup is dropped, and
// a theme without one still reads (#3174).
func TestThemeMakerGitHub(t *testing.T) {
	for in, want := range map[string]string{
		`"stanley-k"`: "stanley-k", `"A1"`: "A1", `""`: "", `5`: "", `["a"]`: "", `"-a"`: "", `"a b"`: "", `"a/b"`: "",
		`"https://github.com/a"`: "", `"a?x=1"`: "", `"<b>a"`: "", `"` + strings.Repeat("a", 40) + `"`: "",
	} {
		th, _, err := CheckTheme([]byte(`{"format":1,"id":"x","name":"X","author":"Stanley","github":` + in + `,"contact":"a@example.com","dark":{"bg":"#000000","text":"#ffffff"}}`))
		if err != nil || th.GitHub != want || th.Author != "Stanley" || th.Contact != "a@example.com" {
			t.Errorf("%s: %q, author %q, contact %q, %v; want %q", in, th.GitHub, th.Author, th.Contact, err, want)
		}
	}
}

func TestCheckThemeNudgesFaintText(t *testing.T) {
	d, _ := json.Marshal(map[string]any{"id": "faint", "name": "Faint",
		"dark":  merge(builtIn[0].Dark, map[string]string{"text-muted": "#333333", "accent-text": "#550000"}),
		"light": merge(builtIn[0].Light, map[string]string{"text": "#eeeeee"})})
	th, nudged, err := CheckTheme(d)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range nudged {
		got = append(got, n.Mode+" "+n.Key)
	}
	if strings.Join(got, ",") != "light text,dark text-muted,dark accent-text" {
		t.Fatalf("nudged: %v", got)
	}
	for mode, p := range map[string]map[string]string{"light": th.Light, "dark": th.Dark} {
		for _, k := range themeRules.MustRead {
			for _, bg := range themeRules.ReadOn {
				a, _ := parseColour(p[k])
				b, _ := parseColour(p[bg])
				if c := colourContrast(a, b); c < 4.5 {
					t.Errorf("%s %s on %s: %.2f", mode, k, bg, c)
				}
			}
		}
	}
}

// installFormerBuiltIns hands Auth Christmas, Ocean and Matrix as installed
// theme packs: they left the app for the theme list, and a pick of one works
// only while its pack is installed.
func installFormerBuiltIns(t *testing.T, f *fixture) {
	t.Helper()
	var packs []PackTheme
	for _, id := range []string{"christmas", "ocean", "matrix"} {
		b, _ := json.Marshal(map[string]any{"id": id, "name": id, "light": map[string]any{"bg": "#ffffff", "text": "#101010"}, "dark": map[string]any{"bg": "#101010", "text": "#f0f0f0"}})
		th, _, err := CheckTheme(b)
		if err != nil {
			t.Fatal(err)
		}
		packs = append(packs, PackTheme{ID: id, Version: "1.0.0", Source: "repo", AssetBase: "/api/v1/public/theme-assets/" + id + "/1.0.0/", Theme: th})
	}
	f.a.SetThemePacks(func() []PackTheme { return packs })
}

func TestMyThemeRoutes(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	installFormerBuiltIns(t, f)
	kid := join(t, f, invite(t, f, own, `{"max_rating":"pg"}`), "kid")

	if resp, out := kid.do(t, f, "GET", "/api/v1/my/theme", ""); resp.StatusCode != 200 || !strings.Contains(out, `"pick":{"id":"holyarrs","mode":"system"`) || !strings.Contains(out, `"saved":false`) {
		t.Fatalf("fresh: %d %s", resp.StatusCode, out)
	}
	// A Kid picks their own look.
	if resp, out := kid.do(t, f, "PUT", "/api/v1/my/theme", `{"id":"christmas","mode":"dark","accent":"#00ff88","colour_blind":true}`); resp.StatusCode != 200 || !strings.Contains(out, `"id":"christmas"`) || !strings.Contains(out, `"saved":true`) {
		t.Fatalf("kid pick: %d %s", resp.StatusCode, out)
	}
	for _, bad := range []string{`{"id":"nope"}`, `{"id":"matrix","mode":"sepia"}`, `{"id":"matrix","accent":"red"}`, `{"id":"matrix","accent":"url(x)"}`, `{"id":"matrix","mine":999}`} {
		if resp, _ := kid.do(t, f, "PUT", "/api/v1/my/theme", bad); resp.StatusCode != 400 {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	// Only the owner or an admin sets the default.
	if resp, _ := kid.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"matrix"}`); resp.StatusCode != 403 {
		t.Fatalf("kid set the default: %d", resp.StatusCode)
	}
	if resp, _ := kid.do(t, f, "GET", "/api/v1/settings/theme", ""); resp.StatusCode != 403 {
		t.Fatalf("kid read the default setting: %d", resp.StatusCode)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"ocean","mode":"light"}`); resp.StatusCode != 200 {
		t.Fatalf("owner default: %d %s", resp.StatusCode, out)
	}
	if resp, out := own.do(t, f, "GET", "/api/v1/settings/theme", ""); resp.StatusCode != 200 || !strings.Contains(out, `"id":"ocean"`) {
		t.Fatalf("owner reads the default: %d %s", resp.StatusCode, out)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"ocean","mode":"light"`) {
		t.Fatalf("owner without a pick gets the default: %s", out)
	}
	if _, out := kid.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"christmas"`) || !strings.Contains(out, `"default":{"id":"ocean"`) {
		t.Fatalf("kid keeps their pick: %s", out)
	}
	if resp, _ := own.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"matrix","mine":1}`); resp.StatusCode != 400 {
		t.Fatalf("own theme as default: %d", resp.StatusCode)
	}
	// A pick of a built-in that was later removed (sakura, neon...) gets the server default, keeping its mode and colour-blind setting.
	if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE user_profiles SET theme = '{"id":"sakura","mode":"dark","colour_blind":true}' WHERE theme LIKE '%christmas%'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, out := kid.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"ocean","mode":"dark"`) || !strings.Contains(out, `"colour_blind":true`) || strings.Contains(out, "sakura") {
		t.Fatalf("removed built-in falls back to the default: %s", out)
	}
}

func TestOwnThemes(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	dark, _ := json.Marshal(builtIn[0].Dark)
	body := `{"id":"mine","name":"Mine","dark":` + strings.Replace(string(dark), `"text-muted":"#a1a1a6"`, `"text-muted":"#222222"`, 1) + `}`
	resp, out := ana.do(t, f, "POST", "/api/v1/my/themes", body)
	if resp.StatusCode != 201 || !strings.Contains(out, `"key":"text-muted"`) {
		t.Fatalf("add: %d %s", resp.StatusCode, out)
	}
	var added struct {
		ID int64 `json:"id"`
	}
	jsonOf(t, out, &added)
	path := "/api/v1/my/themes/" + strconv.FormatInt(added.ID, 10)

	if resp, out := ana.do(t, f, "PUT", "/api/v1/my/theme", `{"mine":`+strconv.FormatInt(added.ID, 10)+`}`); resp.StatusCode != 200 || !strings.Contains(out, `"theme":{"format":1,"id":"mine"`) {
		t.Fatalf("pick own: %d %s", resp.StatusCode, out)
	}
	// Someone else's theme is out of reach.
	for _, m := range []string{"PUT", "DELETE"} {
		if resp, _ := own.do(t, f, m, path, body); resp.StatusCode != 404 {
			t.Errorf("owner %s on ana's theme: %d", m, resp.StatusCode)
		}
	}
	if resp, _ := own.do(t, f, "PUT", "/api/v1/my/theme", `{"mine":`+strconv.FormatInt(added.ID, 10)+`}`); resp.StatusCode != 400 {
		t.Errorf("owner picked ana's theme: %d", resp.StatusCode)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/my/themes", ""); !strings.Contains(out, `"themes":[]`) {
		t.Errorf("owner sees ana's themes: %s", out)
	}
	if resp, out := ana.do(t, f, "PUT", path, strings.Replace(body, `"Mine"`, `"Renamed"`, 1)); resp.StatusCode != 200 {
		t.Fatalf("change: %d %s", resp.StatusCode, out)
	}
	if _, out := ana.do(t, f, "GET", "/api/v1/my/themes", ""); !strings.Contains(out, `"name":"Renamed"`) {
		t.Fatalf("list: %s", out)
	}
	for _, bad := range []string{`{"id":"x","name":"x","light":{},"pad":"` + strings.Repeat("a", 9000) + `"}`, `{"name":"x"}`, `<style>`} {
		if resp, _ := ana.do(t, f, "POST", "/api/v1/my/themes", bad); resp.StatusCode != 400 && resp.StatusCode != 413 {
			t.Errorf("bad theme %.30q: %d", bad, resp.StatusCode)
		}
	}
	if resp, _ := ana.do(t, f, "DELETE", path, ""); resp.StatusCode != 204 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if _, out := ana.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"holyarrs"`) {
		t.Fatalf("a deleted own theme falls back to the default: %s", out)
	}
	for i := 0; i < ownThemesMax; i++ {
		if resp, out := ana.do(t, f, "POST", "/api/v1/my/themes", body); resp.StatusCode != 201 {
			t.Fatalf("add %d: %d %s", i, resp.StatusCode, out)
		}
	}
	if resp, _ := ana.do(t, f, "POST", "/api/v1/my/themes", body); resp.StatusCode != 409 {
		t.Fatalf("over the limit: %d", resp.StatusCode)
	}
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// The sign-in pages see the server default theme before anyone signs in, and
// the admin's custom CSS is its own public stylesheet, sent only when set.
func TestSigninThemeAndCustomCSS(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	installFormerBuiltIns(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	anon := client(t)

	if _, st := call(t, anon, "GET", f.srv.URL+"/api/v1/auth/state", "", nil); !strings.Contains(st, `"theme":{"id":"holyarrs","mode":"system"`) || strings.Contains(st, `"custom_css"`) {
		t.Fatalf("state before a default: %s", st)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"christmas","mode":"dark"}`); resp.StatusCode != 200 {
		t.Fatalf("owner default: %d %s", resp.StatusCode, out)
	}
	if _, st := call(t, anon, "GET", f.srv.URL+"/api/v1/auth/state", "", nil); !strings.Contains(st, `"theme":{"id":"christmas","mode":"dark"`) {
		t.Fatalf("sign-in pages get the default: %s", st)
	}
	if resp, _ := call(t, anon, "GET", f.srv.URL+"/api/v1/public/custom.css", "", nil); resp.StatusCode != 204 {
		t.Fatalf("no custom CSS: %d", resp.StatusCode)
	}

	// Only the owner or an admin reads or sets it.
	if resp, _ := ana.do(t, f, "PUT", "/api/v1/settings/theme/css", `{"css":"body{color:red}"}`); resp.StatusCode != 403 {
		t.Fatalf("member set custom CSS: %d", resp.StatusCode)
	}
	if resp, _ := ana.do(t, f, "GET", "/api/v1/settings/theme/css", ""); resp.StatusCode != 403 {
		t.Fatalf("member read custom CSS: %d", resp.StatusCode)
	}
	for _, bad := range []string{`{"css":"a{}</style><script>alert(1)</script>"}`, `{"css":"` + strings.Repeat("a", customCSSMax+1) + `"}`} {
		if resp, _ := own.do(t, f, "PUT", "/api/v1/settings/theme/css", bad); resp.StatusCode != 400 && resp.StatusCode != 413 {
			t.Errorf("bad css %.30q: %d", bad, resp.StatusCode)
		}
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/settings/theme/css", `{"css":"  .ui-sidebar { outline: 1px solid red }  "}`); resp.StatusCode != 200 || !strings.Contains(out, `"css":".ui-sidebar { outline: 1px solid red }"`) {
		t.Fatalf("owner sets custom CSS: %d %s", resp.StatusCode, out)
	}
	if resp, out := own.do(t, f, "GET", "/api/v1/settings/theme/css", ""); resp.StatusCode != 200 || !strings.Contains(out, ".ui-sidebar") {
		t.Fatalf("owner reads custom CSS: %d %s", resp.StatusCode, out)
	}
	resp, css := call(t, anon, "GET", f.srv.URL+"/api/v1/public/custom.css", "", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/css; charset=utf-8" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || css != ".ui-sidebar { outline: 1px solid red }" {
		t.Fatalf("stylesheet: %d %q %q", resp.StatusCode, resp.Header.Get("Content-Type"), css)
	}
	if _, st := call(t, anon, "GET", f.srv.URL+"/api/v1/auth/state", "", nil); !strings.Contains(st, `"custom_css":true`) {
		t.Fatalf("state says custom CSS is on: %s", st)
	}
	if _, me := ana.do(t, f, "GET", "/api/v1/auth/me", ""); !strings.Contains(me, `"custom_css":true`) {
		t.Fatalf("me says custom CSS is on: %s", me)
	}
	if resp, _ := own.do(t, f, "PUT", "/api/v1/settings/theme/css", `{"css":""}`); resp.StatusCode != 200 {
		t.Fatalf("turn off: %d", resp.StatusCode)
	}
	if resp, _ := call(t, anon, "GET", f.srv.URL+"/api/v1/public/custom.css", "", nil); resp.StatusCode != 204 {
		t.Fatalf("custom CSS off: %d", resp.StatusCode)
	}
}

// A plugin's theme can be picked while the plugin is on; once it is stopped or removed the person gets the server default.
func TestPluginThemePickFallsBack(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	b, _ := json.Marshal(map[string]any{"id": "sunset", "name": "Sunset", "light": map[string]any{"bg": "#fff8f0", "text": "#201010", "accent": "#d04020"}})
	sunset, _, err := CheckTheme(b)
	if err != nil {
		t.Fatal(err)
	}
	on := []PluginTheme{{Plugin: "sun-pack", PluginName: "Sun pack", Theme: sunset}}
	f.a.SetPluginThemes(func() []PluginTheme { return on })
	if _, out := own.do(t, f, "GET", "/api/v1/my/themes", ""); !strings.Contains(out, `"plugins":[{"plugin":"sun-pack","plugin_name":"Sun pack","theme":{`) {
		t.Fatalf("listed: %s", out)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/my/theme", `{"id":"sunset","plugin":"sun-pack","mode":"light"}`); resp.StatusCode != 200 || !strings.Contains(out, `"plugin":"sun-pack"`) || !strings.Contains(out, `"theme":{`) {
		t.Fatalf("pick: %d %s", resp.StatusCode, out)
	}
	for _, bad := range []string{`{"id":"sunset","plugin":"other"}`, `{"id":"matrix","plugin":"sun-pack"}`} {
		if resp, _ := own.do(t, f, "PUT", "/api/v1/my/theme", bad); resp.StatusCode != 400 {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	// Nobody's default can be a plugin's theme.
	if resp, _ := own.do(t, f, "PUT", "/api/v1/settings/theme", `{"id":"sunset","plugin":"sun-pack"}`); resp.StatusCode != 400 {
		t.Fatalf("plugin theme as default: %d", resp.StatusCode)
	}
	// The plugin is stopped: its themes are gone and the pick falls back to the default.
	f.a.SetPluginThemes(func() []PluginTheme { return nil })
	if _, out := own.do(t, f, "GET", "/api/v1/my/theme", ""); !strings.Contains(out, `"pick":{"id":"holyarrs","mode":"system"`) || strings.Contains(out, "sun-pack") {
		t.Fatalf("after the plugin went: %s", out)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/my/themes", ""); !strings.Contains(out, `"plugins":[]`) {
		t.Fatalf("list after the plugin went: %s", out)
	}
}

func TestCheckThemeControls(t *testing.T) {
	for in, want := range map[string]string{`"classic"`: "classic", `"square"`: "square", `"bevel"`: "modern", `7`: "modern", `null`: "modern"} {
		th, _, err := CheckTheme([]byte(`{"id":"x","name":"x","light":{},"shape":{"controls":` + in + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		if th.Shape.Controls != want {
			t.Errorf("controls %s: got %q, want %q", in, th.Shape.Controls, want)
		}
	}
}
