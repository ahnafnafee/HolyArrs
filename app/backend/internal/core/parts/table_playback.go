package parts

// Playback follows the settings for the media server connection.
func init() {
	for _, r := range []string{
		"GET /api/v1/media-servers/{id}/playback",
		"GET /api/v1/media-servers/{id}/playback/{play}/poster",
		"PUT /api/v1/media-servers/{id}/playback",
		"DELETE /api/v1/media-servers/{id}/playback",
		"POST /api/v1/media-servers/{id}/playback/tautulli",
	} {
		routeOwners[r] = Core
	}
}
