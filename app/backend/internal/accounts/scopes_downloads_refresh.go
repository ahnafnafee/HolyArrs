package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The Downloads page's Refresh only asks every Downloader for a fresh read, so
// everyone who can see Downloads may use it.
func init() {
	RoutePerms["POST /api/v1/downloads/refresh"] = webserver.NeedSignedIn
}
