package plugins

import (
	"context"
	"time"
)

// The stand-in list servers here serve the amd64 names; engines that leave
// Platform empty ask for the running machine's, so pin it (#2427: 74 tests
// failed on arm64). TestInstallPicksPlatformBuild sets Platform itself.
func init() { hostArch = "amd64" }

// KeepCycle runs one round of the Keep loop for tests.
func (l *Languages) KeepCycle(ctx context.Context, want []string) error {
	return l.keepCycle(ctx, want)
}

// ClearKeyForTest forgets id's signing key, as an install from before keys
// were kept has none.
func ClearKeyForTest(e *Engine, id string) error { return e.store.SetKey(id, "") }

// KeyForTest is id's recorded signing key.
func KeyForTest(e *Engine, id string) string {
	p, err := e.installed(id)
	if err != nil {
		return ""
	}
	return p.Key
}

// KeepForwardingForTest runs the 1.3.0 upgrade step again.
func KeepForwardingForTest(e *Engine) { e.keepForwarding() }

// LookForFoldersForTest is one look for the folders that were missing.
func LookForFoldersForTest(e *Engine) { e.startReturned(context.Background()) }

// MayTokenForTest says whether a start here may get an API token.
func MayTokenForTest(e *Engine) bool { return e.mayToken() }

// SetRefreshAt sets when Refresh last fetched, to step past its limit.
func SetRefreshAt(h *Handlers, at time.Time) {
	h.refreshMu.Lock()
	h.refreshAt = at
	h.refreshMu.Unlock()
}
