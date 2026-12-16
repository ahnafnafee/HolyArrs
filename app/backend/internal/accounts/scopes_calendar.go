package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The calendar feed and each person's link to it: anyone signed in.
func init() {
	for _, r := range []string{"GET /api/v1/calendar.ics", "GET /api/v1/my/calendar-feed", "POST /api/v1/my/calendar-feed", "DELETE /api/v1/my/calendar-feed"} {
		RoutePerms[r] = webserver.NeedSignedIn
	}
	RouteScopes["GET /api/v1/calendar.ics"] = webserver.ScopeCalendar
	ReadRoutes["GET /api/v1/my/calendar-feed"] = true
}
