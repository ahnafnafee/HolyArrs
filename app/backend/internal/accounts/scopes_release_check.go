package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// A checked release's files: reading its .torrent manages the Library, as a pick does.
func init() {
	RoutePerms["GET /api/v1/releases/check/{id}/files/{rid}"] = webserver.PermManageLibrary
}
