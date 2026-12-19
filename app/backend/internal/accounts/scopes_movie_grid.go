package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

func init() {
	RoutePerms["GET /api/v1/library/grid"] = webserver.NeedSignedIn
}
