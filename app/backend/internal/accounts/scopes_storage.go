package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// What the folder holds, its limits and clearing are the owner's: History
// and the stored answers belong to everyone.
func init() {
	for _, r := range []string{"GET /api/v1/storage", "PUT /api/v1/storage/limits", "POST /api/v1/storage/clear", "POST /api/v1/storage/compact"} {
		RoutePerms[r] = webserver.NeedOwner
	}
}

func init() {
	RouteScopes["GET /api/v1/storage"] = webserver.ScopeAdmin
}
