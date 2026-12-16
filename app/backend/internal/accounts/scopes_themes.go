package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Themes: everyone, Kids included, picks and keeps their own; only the owner
// or an admin sets the server default.
func init() {
	for _, r := range []string{
		"GET /api/v1/my/theme", "PUT /api/v1/my/theme",
		"GET /api/v1/my/themes", "POST /api/v1/my/themes", "PUT /api/v1/my/themes/{id}", "DELETE /api/v1/my/themes/{id}",
	} {
		RoutePerms[r] = webserver.NeedSignedIn
	}
	ReadRoutes["GET /api/v1/my/theme"] = true
	ReadRoutes["GET /api/v1/my/themes"] = true
	RoutePerms["GET /api/v1/settings/theme"] = webserver.NeedUsers
	RouteScopes["GET /api/v1/settings/theme"] = webserver.ScopeAdmin
	RoutePerms["PUT /api/v1/settings/theme"] = webserver.NeedUsers
	RoutePerms["GET /api/v1/settings/theme/css"] = webserver.NeedUsers
	RouteScopes["GET /api/v1/settings/theme/css"] = webserver.ScopeAdmin
	RoutePerms["PUT /api/v1/settings/theme/css"] = webserver.NeedUsers
	// The custom stylesheet is public: the sign-in pages use it too, and it holds no secrets.
	RoutePerms["GET /api/v1/public/custom.css"] = webserver.NeedPublic
	RouteScopes["GET /api/v1/public/custom.css"] = webserver.ScopeAdmin
	// Theme packs: anyone signed in sees the list; admins install, update,
	// remove and import. Pack files are public so the sign-in page can use them.
	RoutePerms["GET /api/v1/theme-packs"] = webserver.NeedSignedIn
	ReadRoutes["GET /api/v1/theme-packs"] = true
	for _, r := range []string{"POST /api/v1/theme-packs/import", "POST /api/v1/theme-packs/{id}", "DELETE /api/v1/theme-packs/{id}", "GET /api/v1/theme-packs/{id}/preview"} {
		RoutePerms[r] = webserver.NeedUsers
	}
	RouteScopes["GET /api/v1/theme-packs/{id}/preview"] = webserver.ScopeAdmin
	RoutePerms["GET /api/v1/public/theme-assets/{id}/{version}/{file...}"] = webserver.NeedPublic
	RouteScopes["GET /api/v1/public/theme-assets/{id}/{version}/{file...}"] = webserver.ScopeAdmin
}
