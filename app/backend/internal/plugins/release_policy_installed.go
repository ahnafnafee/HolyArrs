package plugins

import "slices"

// ReleasePolicyScope is the grant a release-policy provider holds.
const ReleasePolicyScope = "sources.release-policy"

// ReleasePolicyAvailable says whether id is still an installed release-policy
// provider whose approved grant covers the scope, from persistent state alone.
// A plugin that stopped or failed to start by itself still counts: its holds
// stay until the owner turns it off, removes it or changes what it may do.
func (e *Engine) ReleasePolicyAvailable(id string) bool {
	if e.init() != nil {
		return false
	}
	p, err := e.installed(id)
	if err != nil {
		return false
	}
	if !p.Enabled && (p.DisabledReason == stoppedByOwner || p.DisabledReason == devOffReason) {
		return false
	}
	return slices.Contains(e.GrantedScopes(id), ReleasePolicyScope)
}
