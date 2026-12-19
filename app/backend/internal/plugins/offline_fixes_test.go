package plugins_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// The theme list is kept on disk, so a restart while the theme site can't
// be reached (offline mode, for example) still lists every theme.
func TestThemeListKeptAcrossRestart(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
	p := ts.packs(t)
	if l := p.List(context.Background()); len(l.Packs) != 1 || l.Error != "" {
		t.Fatalf("first list: %+v", l)
	}
	ts.srv.Close() // the theme site can't be reached
	t.Setenv(outbound.EnvOffline, "on")
	p2 := &plugins.ThemePacks{Dir: p.Dir, ListURL: p.ListURL, Keys: p.Keys, Engine: p.Engine}
	l := p2.List(context.Background())
	if len(l.Packs) != 1 || l.Packs[0].ID != "ocean" || !l.Offline {
		t.Fatalf("list after restart: %+v", l)
	}
}

// Installs while offline mode is on answer a plain "Offline mode is on".
func TestThemeInstallOfflineMessage(t *testing.T) {
	ts := newThemeServer(t)
	p := ts.packs(t)
	t.Setenv(outbound.EnvOffline, "on")
	m := http.NewServeMux()
	(&plugins.ThemePackHandlers{Packs: p}).Routes(m)
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/theme-packs/ocean", nil))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Offline mode is on") {
		t.Fatalf("install offline: %d %s", rec.Code, rec.Body)
	}
}

func TestRefreshOfflineMessage(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	t.Setenv(outbound.EnvOffline, "on")
	out := call(t, mux(e), "POST", "/api/v1/plugins/refresh", http.StatusConflict)
	if s, _ := out["error"].(string); !strings.Contains(s, "Offline mode is on") {
		t.Fatalf("refresh offline: %v", out)
	}
}

// A fresh data folder has no plugins folder yet; the first check makes it.
func TestBlocklistCheckFreshFolder(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if err := e.CheckBlocklist(context.Background()); err != nil {
		t.Fatalf("first check: %v", err)
	}
}
