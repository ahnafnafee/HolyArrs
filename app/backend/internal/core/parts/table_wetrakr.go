package parts

// The WeTrakr watchlist routes belong to Requests.
func init() {
	for _, r := range []string{
		"GET /api/v1/my/wetrakr",
		"PUT /api/v1/my/wetrakr",
		"POST /api/v1/my/wetrakr",
		"DELETE /api/v1/my/wetrakr",
		"POST /api/v1/my/wetrakr/check",
		"POST /api/v1/my/wetrakr/sync",
		"GET /api/v1/settings/wetrakr",
		"PUT /api/v1/settings/wetrakr",
	} {
		routeOwners[r] = wishlist
	}
}
