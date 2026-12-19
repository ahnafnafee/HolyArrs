package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The list hook routes take a plugin token only; the handler refuses people.
// The picker of plugin lists is part of Outside lists settings.
func init() {
	RoutePerms["GET /api/v1/plugin-hooks/lists"] = webserver.NeedOwner
	RoutePerms["POST /api/v1/plugin-hooks/lists"] = webserver.NeedOwner
	RoutePerms["GET /api/v1/outside-lists/plugin-lists"] = webserver.PermSettings
}
