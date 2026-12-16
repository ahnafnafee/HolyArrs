package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// /metrics sits outside /api, so its rules are kept together here.
func init() {
	RoutePerms["GET /metrics"] = webserver.PermManageLibrary
	ScopeNotes[webserver.ScopeMetrics] = "The counts at /metrics only, for Prometheus. The route is off unless HOLYARRS_METRICS=1."
}
