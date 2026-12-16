package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The media server hook routes take a plugin token only; the handler refuses people.
func init() {
	RoutePerms["GET /api/v1/plugin-hooks/mediaserver"] = webserver.NeedOwner
	RoutePerms["POST /api/v1/plugin-hooks/mediaserver"] = webserver.NeedOwner
}
