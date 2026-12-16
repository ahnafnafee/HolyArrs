package accounts

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A metrics_read key reaches /metrics and nothing else; a plain read key
// does not reach /metrics.
func TestMetricsScope(t *testing.T) {
	if got := RouteScope("GET /metrics"); got != webserver.ScopeMetrics {
		t.Fatalf("scope = %q", got)
	}
	for _, held := range []string{webserver.ScopeRead, webserver.ScopeHealthRead, webserver.ScopeMCP, webserver.ScopeWrite} {
		if webserver.ScopesCover([]string{held}, webserver.ScopeMetrics) {
			t.Errorf("%s covers metrics", held)
		}
	}
	for _, other := range []string{webserver.ScopeHealthRead, webserver.ScopeRead, webserver.ScopeWrite, webserver.ScopeAdmin, webserver.ScopeControl, webserver.ScopeMCP} {
		if webserver.ScopesCover([]string{webserver.ScopeMetrics}, other) {
			t.Errorf("metrics_read covers %s", other)
		}
	}
}
