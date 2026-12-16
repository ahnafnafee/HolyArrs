package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// A Source's browser-add-on login hand-off: settings people make the code; the
// add-on sends it with no sign-in, because the one-time code is the key.
func init() {
	RoutePerms["POST /api/v1/sources/{id}/handoff"] = webserver.PermSettings
	RoutePerms["POST /api/v1/sources/handoff"] = webserver.NeedPublic
}
