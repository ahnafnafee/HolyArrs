package parts

// My account's outside sign-ins: each person's own Trakt and Simkl sign-ins, and the owner's Simkl app. They are
// part of the core app, like the owner's Trakt sign-in in Settings.
func init() {
	for _, r := range []string{
		"GET /api/v1/my/trakt", "PUT /api/v1/my/trakt", "POST /api/v1/my/trakt", "POST /api/v1/my/trakt/check", "DELETE /api/v1/my/trakt",
		"GET /api/v1/my/simkl", "PUT /api/v1/my/simkl", "POST /api/v1/my/simkl", "POST /api/v1/my/simkl/check", "DELETE /api/v1/my/simkl",
		"GET /api/v1/settings/simkl-key", "PUT /api/v1/settings/simkl-key",
	} {
		routeOwners[r] = Core
	}
}
