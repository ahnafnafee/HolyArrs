package parts

// The media server hook: a plugin that acts as a media server polls it for
// work. It is part of the core app, like the other plugin hooks.
func init() {
	for _, r := range []string{"GET /api/v1/plugin-hooks/mediaserver", "POST /api/v1/plugin-hooks/mediaserver"} {
		routeOwners[r] = Core
	}
}
