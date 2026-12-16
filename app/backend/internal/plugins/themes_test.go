package plugins_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

func TestManifestThemesField(t *testing.T) {
	raw, _ := os.ReadFile(filepath.Join("testdata", "tailscale-plugin.json"))
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["themes"] = []string{"themes/a.json", "../escape.json"}
	m["sha256"] = strings.Repeat("a", 64)
	b, _ := json.Marshal(m)
	got, err := plugins.ParseManifest(b)
	if err != nil {
		t.Fatalf("a bad theme path must never refuse the manifest: %v", err)
	}
	if len(got.Themes) != 2 {
		t.Fatalf("themes: %v", got.Themes)
	}
}

// Good theme files show while the plugin is on; hostile ones are skipped with
// a warning and never stop the install; stop and remove take the themes away.
func TestPluginThemes(t *testing.T) {
	ls, pub := newListServer(t)
	var m map[string]any
	_ = json.Unmarshal(ls.manifest, &m)
	m["themes"] = []string{"themes/sunset.json", "themes/big.json", "themes/script.json", "themes/neon.json", "themes/missing.json", "/etc/passwd", "themes/sunset.json"}
	ls.manifest, _ = json.Marshal(m)
	sum := hashOf(pluginFile)
	zero := uint64(0)
	ls.list = ls.sign(plugins.List{Kind: plugins.KindPlugins, Counter: 1, MinBlocklistCounter: &zero,
		Entries: []plugins.Entry{{ID: "tailscale", Version: "1.0.0", SHA256: sum, ManifestSHA256: hashOf(ls.manifest)}}})
	files := map[string]string{
		"sunset.json": `{"id":"sunset","name":"Sunset","light":{"bg":"#fff8f0","text":"#201010","accent":"#d04020"}}`,
		"big.json":    `{"id":"big","name":"Big","light":{"bg":"#ffffff"},"pad":"` + strings.Repeat("x", 9000) + `"}`,
		"script.json": `{"id":"x","name":"<script>","light":{"bg":"url(https://evil.example)"},"css":"body{display:none}"}`,
		"neon.json":   `{"id":"holyarrs","name":"Fake HolyArrs","light":{"bg":"#000000"}}`,
	}
	inner := ls.srv.Config.Handler
	ls.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, "/list/plugins/tailscale/1.0.0/themes/"); ok {
			if f, ok := files[name]; ok {
				w.Write([]byte(f))
				return
			}
			http.NotFound(w, r)
			return
		}
		inner.ServeHTTP(w, r)
	})
	e, _ := newEngine(t, ls, pub)
	h := mux(e)
	call(t, h, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)

	got := e.Themes()
	// The hostile file is cleaned like an imported one: markup and addresses never get through.
	if len(got) != 2 || got[0].Theme.ID != "sunset" || got[0].PluginName != "Tailscale" || got[0].Plugin != "tailscale" || got[1].Theme.ID != "x" {
		t.Fatalf("themes: %+v", got)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "url(") || strings.Contains(string(b), "<script") || strings.Contains(string(b), "display:none") {
		t.Fatalf("hostile values kept: %s", b)
	}
	warn := row(t, call(t, h, "GET", "/api/v1/plugins", http.StatusOK), "tailscale")["theme_warnings"]
	ws, _ := warn.([]any)
	if len(ws) != 5 {
		t.Fatalf("warnings: %v", warn)
	}
	for _, w := range ws {
		if strings.Contains(w.(string), "evil.example") {
			t.Fatalf("a warning repeats file content: %v", w)
		}
	}

	call(t, h, "POST", "/api/v1/plugins/tailscale/stop", http.StatusOK)
	if got := e.Themes(); len(got) != 0 {
		t.Fatalf("stopped plugin still has themes: %+v", got)
	}
	call(t, h, "POST", "/api/v1/plugins/tailscale/start", http.StatusOK)
	if len(e.Themes()) != 2 {
		t.Fatal("themes did not come back on start")
	}
	call(t, h, "DELETE", "/api/v1/plugins/tailscale", http.StatusOK)
	if got := e.Themes(); len(got) != 0 {
		t.Fatalf("removed plugin still has themes: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(e.Dir, ".themes", "tailscale.json")); !os.IsNotExist(err) {
		t.Fatalf("theme file left behind: %v", err)
	}
}
