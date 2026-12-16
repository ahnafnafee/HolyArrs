package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The file change hook (held back): a plugin token only; the handler refuses
// people.
func init() {
	RoutePerms["GET /api/v1/plugin-hooks/process"] = webserver.NeedOwner
	RoutePerms["POST /api/v1/plugin-hooks/process"] = webserver.NeedOwner
	RouteScopes["GET /api/v1/plugin-hooks/process"] = webserver.ScopeAdmin
}
