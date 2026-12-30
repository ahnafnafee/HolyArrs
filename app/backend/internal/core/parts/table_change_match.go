package parts

// Changing a title's match follows the title's own part.
func init() { routeOwners["POST /api/v1/titles/{id}/match"] = ByTitle }
