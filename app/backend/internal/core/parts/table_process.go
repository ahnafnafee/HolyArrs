package parts

// Changing new files after import with a plugin (held back): the plugin's
// hook is core, like the other hooks, and the Job goes with the media parts.
func init() {
	routeOwners["GET /api/v1/plugin-hooks/process"] = Core
	routeOwners["POST /api/v1/plugin-hooks/process"] = Core
	jobOwners["process_file"] = Media
	loopOwners["jobs_process"] = Core
}
