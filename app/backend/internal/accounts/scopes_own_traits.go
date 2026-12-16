package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Renaming a trait brought from an old app is a settings change.
func init() {
	RoutePerms["PUT /api/v1/own-traits/{id}/name"] = webserver.PermSettings
}
