package parts

// Saved trailers: the settings go with the media parts, a title's trailer
// with its title.
func init() {
	routeOwners["GET /api/v1/settings/trailers"] = Media
	routeOwners["PUT /api/v1/settings/trailers"] = Media
	routeOwners["GET /api/v1/titles/{id}/trailer"] = ByTitle
	routeOwners["POST /api/v1/titles/{id}/trailer"] = ByTitle
	jobOwners["save_trailer"] = ByTitle
	loopOwners["saved_trailers"] = Media
	// A download writes into the Library folder.
	HandsOffKinds["save_trailer"] = true
	HandsOffRoutes["POST /api/v1/titles/{id}/trailer"] = true
}
