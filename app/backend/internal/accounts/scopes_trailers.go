package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Saved trailers: the settings for settings people, a title's download for
// those who manage the Library.
func init() {
	RoutePerms["GET /api/v1/settings/trailers"] = webserver.PermSettings
	RoutePerms["PUT /api/v1/settings/trailers"] = webserver.PermSettings
	RoutePerms["GET /api/v1/titles/{id}/trailer"] = webserver.PermManageLibrary
	RoutePerms["POST /api/v1/titles/{id}/trailer"] = webserver.PermManageLibrary
	RouteScopes["GET /api/v1/settings/trailers"] = webserver.ScopeAdmin
	ReadRoutes["GET /api/v1/titles/{id}/trailer"] = true
}
