package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The Tailscale Funnel switch (#1604): owner only, like the device name.
func init() {
	RoutePerms["POST /api/v1/plugins/{id}/remote/funnel"] = webserver.NeedOwner
}
