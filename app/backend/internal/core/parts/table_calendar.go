package parts

// The calendar feed and each person's link to it: on with the Calendar.
func init() {
	for _, r := range []string{"GET /api/v1/calendar.ics", "GET /api/v1/my/calendar-feed", "POST /api/v1/my/calendar-feed", "DELETE /api/v1/my/calendar-feed"} {
		routeOwners[r] = Media
	}
}
