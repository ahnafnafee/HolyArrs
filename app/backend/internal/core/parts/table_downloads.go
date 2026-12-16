package parts

// Followed release groups, a Download's piece order and the Downloads
// refresh: part of the core app.
func init() {
	for _, r := range []string{
		"GET /api/v1/followed-groups", "POST /api/v1/followed-groups", "PUT /api/v1/followed-groups/{id}", "DELETE /api/v1/followed-groups/{id}",
		"GET /api/v1/followed-groups/releases", "POST /api/v1/followed-groups/releases/{id}/download",
		"GET /api/v1/downloads/{id}/piece-order", "PUT /api/v1/downloads/{id}/piece-order", "POST /api/v1/downloads/refresh",
	} {
		routeOwners[r] = Core
	}
}
