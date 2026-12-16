package parts

// Check files against disk: on with the media parts.
func init() {
	routeOwners["GET /api/v1/library-folders/{id}/disk-check"] = Media
	routeOwners["POST /api/v1/library-folders/{id}/disk-check"] = Media
}
