package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Check files against disk: looking and fixing both manage the Library.
func init() {
	RoutePerms["GET /api/v1/library-folders/{id}/disk-check"] = webserver.PermManageLibrary
	RoutePerms["POST /api/v1/library-folders/{id}/disk-check"] = webserver.PermManageLibrary
}
