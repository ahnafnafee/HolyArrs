package discover

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
)

// MetricsEnv switches /metrics on.
const MetricsEnv = "HOLYARRS_METRICS"

// downloadStates are the states of a download still on the list; each is
// always written, so an alert never meets a missing series.
var downloadStates = []string{"sent", "queued", "downloading", "stalled", "paused", "finished", "seeding", "failed"}

// metrics answers GET /metrics in the Prometheus text format. It is off
// until switched on, answers an API key only, and holds counts and fixed
// labels only: never a title, a name or a path.
func (h *Handlers) metrics(w http.ResponseWriter, r *http.Request) {
	if os.Getenv(MetricsEnv) != "1" {
		http.NotFound(w, r)
		return
	}
	if who, ok := webserver.From(r.Context()); !ok || who.Via != "api_key" {
		webserver.Fail(w, http.StatusUnauthorized, "send an API key with the "+webserver.ScopeMetrics+" scope")
		return
	}
	ctx, db := r.Context(), h.Store.Read()
	problems, err := health.ProblemCounts(ctx, db)
	if err != nil {
		webserver.Internal(w, "metrics", err)
		return
	}
	queue, err := downloads.StateCounts(ctx, db)
	if err != nil {
		webserver.Internal(w, "metrics", err)
		return
	}
	// The same numbers as Your Library on Home, for the parts that are on.
	kinds := h.homeKinds()
	max := h.KidMax(r)
	where, args := homeWhere(kinds, max)
	library, err := h.cachedHomeLibraryCounts(ctx, where, args, time.Now(), kinds, max)
	if err != nil {
		webserver.Internal(w, "metrics", err)
		return
	}
	var b strings.Builder
	gauge := func(name, help string) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
	}
	line := func(name, label, value string, n int) {
		fmt.Fprintf(&b, "%s{%s=%q} %d\n", name, label, value, n)
	}
	gauge("holyarrs_health_problems", "Open health problems.")
	for _, level := range []string{"warning", "error"} {
		line("holyarrs_health_problems", "level", level, problems[level])
	}
	gauge("holyarrs_downloads", "Items on the download list.")
	for _, state := range downloadStates {
		line("holyarrs_downloads", "state", state, queue[state])
	}
	gauge("holyarrs_library_titles", "Titles in the Library.")
	for _, k := range kinds {
		line("holyarrs_library_titles", "kind", k, library[k].Titles)
	}
	items := map[string]string{"movie": "movie", "show": "episode", "artist": "track"}
	gauge("holyarrs_missing", "Missing movies, episodes and tracks.")
	for _, k := range kinds {
		line("holyarrs_missing", "kind", items[k], library[k].Missing)
	}
	gauge("holyarrs_below_good_enough", "Movies, episodes and tracks under Good enough.")
	for _, k := range kinds {
		line("holyarrs_below_good_enough", "kind", items[k], library[k].Better)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}
