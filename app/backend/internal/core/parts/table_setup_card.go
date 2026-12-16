package parts

// The Finish setup card belongs to setup, which is always on.
func init() {
	routeOwners["POST /api/v1/auth/setup/hide-card"] = Core
}
