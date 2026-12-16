package accounts

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A plugin page call by anyone but the owner runs as that person: the handler
// sees their id, role and age limit and not a plugin that sees every row, and
// a route they may not use stays closed whatever the plugin holds.
func TestPluginPageViewer(t *testing.T) {
	var seen webserver.Caller
	h := func(w http.ResponseWriter, r *http.Request) { seen, _ = webserver.From(r.Context()) }
	m := http.NewServeMux()
	for _, p := range []string{"GET /api/v1/asks", "POST /api/v1/asks", "GET /api/v1/titles", "GET /api/v1/users"} {
		m.HandleFunc(p, h)
	}
	scopes := PluginScopeList()
	IssuePluginToken("p", scopes)
	defer RevokePluginToken("p")
	kid := webserver.Caller{Via: "session", UserID: 4, Name: "Sam", Role: webserver.RoleMember, MaxRating: "PG", Perms: []webserver.Perm{RoutePerms["POST /api/v1/asks"]}}
	boss := webserver.Caller{Via: "session", UserID: 1, Role: webserver.RoleOwner}
	call := func(viewer webserver.Caller, method, path string) int {
		seen = webserver.Caller{}
		r := httptest.NewRequest(method, path, nil)
		_, pattern := m.Handler(r)
		who := PluginPageCaller("p", scopes, viewer, pattern)
		w := httptest.NewRecorder()
		Gate(m).ServeHTTP(w, r.WithContext(webserver.ContextWith(r.Context(), who)))
		return w.Code
	}
	for _, c := range [][2]string{{"GET", "/api/v1/titles"}, {"GET", "/api/v1/asks"}, {"POST", "/api/v1/asks"}} {
		if code := call(kid, c[0], c[1]); code != http.StatusOK || seen.UserID != 4 || seen.MaxRating != "PG" || seen.IsPlugin() {
			t.Errorf("kid %v: %d %+v", c, code, seen)
		}
	}
	if code := call(kid, "GET", "/api/v1/users"); code != http.StatusForbidden {
		t.Errorf("kid reading people: %d", code)
	}
	// The owner's calls stay the plugin's own, except where a person is needed.
	if code := call(boss, "GET", "/api/v1/titles"); code != http.StatusOK || seen.UserID != 0 || !seen.IsPlugin() {
		t.Errorf("owner reading titles: %d %+v", code, seen)
	}
	if code := call(boss, "POST", "/api/v1/asks"); code != http.StatusOK || seen.UserID != 1 {
		t.Errorf("owner making a request: %d %+v", code, seen)
	}
	late := webserver.Caller{Via: "session", UserID: 2, Role: webserver.RoleAdmin, MustTwoFactor: true}
	if code := call(late, "GET", "/api/v1/titles"); code != http.StatusForbidden {
		t.Errorf("an admin who still has to turn on two-factor: %d", code)
	}
}
