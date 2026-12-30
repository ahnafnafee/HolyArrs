package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Change which movie, show or artist a title is: managing the Library.
func init() { RoutePerms["POST /api/v1/titles/{id}/match"] = webserver.PermManageLibrary }
