package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// Household playback is the owner's only; the handler also refuses keys.
func init() {
	RoutePerms["GET /api/v1/media-servers/{id}/playback"] = webserver.NeedOwner
	RoutePerms["GET /api/v1/media-servers/{id}/playback/{play}/poster"] = webserver.NeedOwner
	RoutePerms["PUT /api/v1/media-servers/{id}/playback"] = webserver.NeedOwner
	RoutePerms["DELETE /api/v1/media-servers/{id}/playback"] = webserver.NeedOwner
	RoutePerms["POST /api/v1/media-servers/{id}/playback/tautulli"] = webserver.NeedOwner
}
