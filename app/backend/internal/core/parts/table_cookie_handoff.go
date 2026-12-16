package parts

// The browser add-on's login hand-off belongs to Sources, which are core.
func init() {
	routeOwners["POST /api/v1/sources/{id}/handoff"] = Core
	routeOwners["POST /api/v1/sources/handoff"] = Core
}
