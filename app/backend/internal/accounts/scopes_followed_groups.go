package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Followed release groups are a Settings list: a key needs admin to read
// it, and plugins never reach it.
func init() {
	for r, p := range map[string]webserver.Perm{
		"GET /api/v1/followed-groups":                         webserver.PermSettings,
		"POST /api/v1/followed-groups":                        webserver.PermSettings,
		"PUT /api/v1/followed-groups/{id}":                    webserver.PermSettings,
		"DELETE /api/v1/followed-groups/{id}":                 webserver.PermSettings,
		"GET /api/v1/followed-groups/releases":                webserver.PermSettings,
		"POST /api/v1/followed-groups/releases/{id}/download": webserver.PermSettings,
	} {
		RoutePerms[r] = p
	}
	RouteScopes["GET /api/v1/followed-groups"] = webserver.ScopeAdmin
	RouteScopes["GET /api/v1/followed-groups/releases"] = webserver.ScopeAdmin
}
