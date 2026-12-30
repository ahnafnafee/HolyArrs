package migrate

import (
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// maxSourceLimit is the most searches or picks per window a Source takes.
const maxSourceLimit = 10000

// sourceLimitsFor reads Prowlarr's search and grab limits, nil when the
// indexer has none. One over the most a Source takes becomes that most: it
// stays under what the owner allowed, and is never dropped to no limit.
func sourceLimitsFor(settings map[string]any) *domain.SourceLimits {
	limit := func(key string) int {
		n, _ := setNum(settings, key)
		return int(min(max(n, 0), maxSourceLimit))
	}
	l := domain.SourceLimits{SearchesPerWindow: limit("baseSettings.queryLimit"), GrabsPerWindow: limit("baseSettings.grabLimit"), WindowSeconds: 86400}
	if l.SearchesPerWindow == 0 && l.GrabsPerWindow == 0 {
		return nil
	}
	// The unit is 0 or "day" (Prowlarr's default), 1 or "hour".
	if unit := strings.TrimSpace(setStr(settings, "baseSettings.limitsUnit")); unit == "1" || strings.EqualFold(unit, "hour") {
		l.WindowSeconds = 3600
	}
	return &l
}

// minSeedersFor reads the fewest seeders an indexer takes: its own setting,
// or the one of its Prowlarr sync profile, as Prowlarr hands them to its
// apps. A profile's 1 is Prowlarr's default and what a Source starts with, so
// it is left out and never replaces a number set in Sonarr or Radarr.
func minSeedersFor(settings, profile map[string]any) (int64, bool) {
	if n, ok := setNum(settings, "minimumSeeders", "torrentBaseSettings.appMinimumSeeders"); ok {
		return n, true
	}
	n, ok := setNum(profile, "minimumSeeders")
	return n, ok && n > 1
}

// profileCameOver says an indexer that becomes a Source uses this Prowlarr
// sync profile, so its switches and seeders are on that Source.
func profileCameOver(s *Snapshot, profile map[string]any) bool {
	id := num(anyKey(profile, "id"))
	return id > 0 && slices.ContainsFunc(s.Indexers, func(ix Provider) bool {
		switch strings.ToLower(ix.Kind) {
		case "torznab", "newznab", "torrentrssindexer":
			return num(anyKey(ix.Settings, "link.appprofileid")) == id
		}
		return false
	})
}
