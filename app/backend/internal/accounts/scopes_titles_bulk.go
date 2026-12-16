package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Several titles at once from the Library.
func init() {
	for _, r := range []string{"POST /api/v1/titles/delete", "POST /api/v1/titles/relink/suggest", "POST /api/v1/titles/relink"} {
		RoutePerms[r] = webserver.PermManageLibrary
	}
}
