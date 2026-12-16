package ai

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// recentFailures is how many of a Source's failed calls list_sources shows.
const recentFailures = 5

// The outside text in each read tool's answer.
var (
	downloadsOutside = outside{
		names:  []string{"downloads.name", "downloads.tags", "downloads.category", "downloads.tracker"},
		lines:  []string{"downloads.text", "downloads.refused_why", "downloads.processing_note"},
		errors: []string{"downloads.clear_waiting.reason"},
	}
	decisionOutside = outside{
		names: []string{"items.release_name", "items.import_file", "items.copy.name", "items.incoming.name",
			"items.copy.read.group", "items.incoming.read.group", "items.copy.read.edition", "items.incoming.read.edition"},
		lines: []string{"items.reason"},
	}
	detailOutside = outside{
		names:  []string{"download.name", "download.tags", "download.category", "download.tracker"},
		lines:  []string{"download.text", "download.refused_why", "download.processing_note", "log.summary"},
		errors: []string{"download.clear_waiting.reason", "torrent_error", "trackers.tracker", "trackers.message"},
	}
	healthOutside = outside{errors: []string{"states.reason", "checks.message", "downloaders.error"}}
)

func toolDownloads(h *Handlers, r *http.Request, who webserver.Caller, _ map[string]any) (any, error) {
	v, err := h.read(r, who, "/api/v1/downloads/view?outside_limit=5000")
	out, ok := v.(map[string]any)
	if err != nil || !ok {
		return v, err
	}
	// The answer is cut to its first rows, so the ones that need a look go
	// first, then what is moving, then the finished ones.
	if list, ok := out["downloads"].([]any); ok {
		slices.SortStableFunc(list, func(a, b any) int { return downloadRank(a) - downloadRank(b) })
		out["total"] = len(list)
	}
	return out, nil
}

// downloadRank orders the downloads for an AI: 0 stuck, 1 under way, 2 done.
func downloadRank(v any) int {
	row, _ := v.(map[string]any)
	phase, _ := row["phase"].(string)
	switch {
	case row["replaced"] == true:
		return 2 // a failed copy HolyArrs already moved on from
	case phase == "stalled", phase == "failed", phase == "needs_a_decision", phase == "import_refused", row["refused_why"] != nil && row["refused_why"] != "":
		return 0
	case phase == "done", phase == "removed", phase == "vanished":
		return 2
	}
	return 1
}

// toolDownloadDetail is one download's row from the Downloads screen, with
// the Info and Log its details pane shows.
func toolDownloadDetail(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	id := num(args, "id")
	if id <= 0 {
		return nil, failure{"send id, the number of a download from downloads"}
	}
	// The REST read scope does not reach the details pane's routes, and
	// widening it would hand them to every read key. These two fixed GETs go
	// through; the key's See box and the person's permission still apply.
	pane := func(part string) (int, any) {
		return h.call(r, who, webserver.ScopeAdmin, http.MethodGet, fmt.Sprintf("/api/v1/downloads/%d/%s", id, part), nil)
	}
	code, v := pane("detail")
	if code != http.StatusOK {
		return nil, failure{routeError(code, v)}
	}
	out, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	view, err := h.read(r, who, "/api/v1/downloads/view?outside_limit=1")
	if err != nil {
		return nil, err
	}
	// An old download may be past the screen's list; its detail still answers.
	all := rows(view, "downloads")
	if i := slices.IndexFunc(all, func(row map[string]any) bool { n, _ := row["id"].(float64); return int64(n) == id }); i >= 0 {
		out["download"] = all[i]
	} else if len(who.HiddenParts) > 0 {
		// The screen leaves a hidden part's downloads out; so does this.
		return nil, failure{"no such download"}
	}
	if out["torrent"] != nil {
		// What each tracker last said is often the reason. The same answer
		// lists the peers' addresses; those stay out.
		if code, v := pane("swarm"); code == http.StatusOK {
			trackers := []any{}
			for _, t := range rows(v, "trackers") {
				if t["fixed"] == true {
					continue
				}
				item := pick(t, "status", "message", "seeds", "peers")
				item["tracker"] = t["url"]
				trackers = append(trackers, item)
			}
			out["trackers"] = trackers
		} else {
			out["trackers_unavailable"] = true
		}
	}
	return out, nil
}

// toolListSources is each Source's health and recent failures. Its
// addresses, keys and proxy stay out.
func toolListSources(h *Handlers, r *http.Request, who webserver.Caller, _ map[string]any) (any, error) {
	v, err := h.read(r, who, "/api/v1/sources")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, s := range rows(v, "sources") {
		item := pick(s, "id", "name", "protocol", "format", "state", "health", "summary")
		sum, _ := s["summary"].(map[string]any)
		if n, _ := sum["failures_24h"].(float64); n > 0 {
			st, err := h.read(r, who, fmt.Sprintf("/api/v1/sources/%v/stats", s["id"]))
			if err != nil {
				return nil, err
			}
			failed := []any{}
			for _, c := range rows(st, "recent") {
				if c["ok"] == false && len(failed) < recentFailures {
					failed = append(failed, pick(c, "at", "op", "error_kind"))
				}
			}
			item["recent_failures"] = failed
		}
		out = append(out, item)
	}
	return map[string]any{"sources": out}, nil
}

// toolHealth is the parts' states, with the metadata server's.
func toolHealth(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	v, err := h.read(r, who, "/api/v1/health/states")
	out, ok := v.(map[string]any)
	if err != nil || !ok {
		return v, err
	}
	if list, ok := out["states"].([]any); ok {
		troubleFirst(list)
		out["states"] = list[:min(len(list), listMax)]
	}
	if m, err := h.read(r, who, "/api/v1/metadata/health"); err == nil {
		out["metadata_server"] = m
	}
	if args["detail"] == true {
		if err := healthDetail(h, r, who, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// troubleFirst puts what is broken before what is slow or waiting, and
// what is fine last.
func troubleFirst(list []any) {
	rank := func(v any) int {
		row, _ := v.(map[string]any)
		switch row["state"] {
		case "error", "failed":
			return 0
		case "ok", "running":
			return 2
		}
		return 1
	}
	slices.SortStableFunc(list, func(a, b any) int { return rank(a) - rank(b) })
}

// healthDetail adds what the Health page shows: each check, each Downloader
// and each Library folder's disk.
func healthDetail(h *Handlers, r *http.Request, who webserver.Caller, out map[string]any) error {
	checks, err := h.read(r, who, "/api/v1/health/checks")
	if err != nil {
		return err
	}
	list := []any{}
	for _, c := range rows(checks, "checks") {
		list = append(list, pick(c, "kind", "subject", "state", "message", "since"))
	}
	troubleFirst(list)
	out["checks"] = list

	clients, err := h.read(r, who, "/api/v1/downloads/clients")
	if err != nil {
		return err
	}
	list = []any{}
	for _, c := range rows(clients, "clients") {
		item := pick(c, "id", "name", "kind", "protocol", "error")
		item["reachable"] = item["error"] == nil
		if s, ok := c["status"].(map[string]any); ok {
			for k, v := range pick(s, "paused", "speed", "up_speed", "free_space", "connection") {
				// Below zero is a client that did not say.
				if n, isNum := v.(float64); !isNum || n >= 0 {
					item[k] = v
				}
			}
		}
		list = append(list, item)
	}
	out["downloaders"] = list

	disks, err := h.read(r, who, "/api/v1/health/disks")
	if err != nil {
		return err
	}
	list = []any{}
	for _, d := range rows(disks, "disks") {
		list = append(list, pick(d, "label", "kind", "free_bytes", "total_bytes", "full_on"))
	}
	out["library_disks"] = list
	return nil
}
