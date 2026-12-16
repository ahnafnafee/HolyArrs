package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// A torrent's piece order is read and set like its file priorities: by
// people who manage the Library, and by admin-scope keys only.
func init() {
	for _, r := range []string{"GET /api/v1/downloads/{id}/piece-order", "PUT /api/v1/downloads/{id}/piece-order"} {
		RoutePerms[r] = webserver.PermManageLibrary
		RouteScopes[r] = webserver.ScopeAdmin
	}
}
