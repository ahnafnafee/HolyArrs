package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The Finish setup card: only the owner hides it.
func init() {
	RoutePerms["POST /api/v1/auth/setup/hide-card"] = webserver.NeedOwner
}
