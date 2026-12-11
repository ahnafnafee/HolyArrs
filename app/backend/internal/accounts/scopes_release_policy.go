package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The release-policy hook routes take a plugin token only; the handler refuses people.
func init() {
	RoutePerms["GET /api/v1/plugin-hooks/release-policy"] = webserver.NeedOwner
	RoutePerms["POST /api/v1/plugin-hooks/release-policy"] = webserver.NeedOwner
}
