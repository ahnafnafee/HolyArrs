package arrapi

import (
	"strconv"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// seedGoalOf reads Prowlarr's seed ratio and times. A missing, empty or
// odd value counts as unset, so a sync never fails over it. The pack time
// is the season-pack time for shows and the discography time for music.
func (h *handler) seedGoalOf(m map[string]any) *domain.SourceSeedGoal {
	var g domain.SourceSeedGoal
	if v, ok := fieldValue(m, "seedCriteria.seedRatio"); ok {
		if f, ok := toFloat(v); ok && f > 0 && f <= 1000 {
			g.Ratio = &f
		}
	}
	minutes := func(name string) *int {
		v, _ := fieldValue(m, name)
		if n, ok := toInt(v); ok && n > 0 && n <= 525600 {
			return &n
		}
		return nil
	}
	g.Minutes = minutes("seedCriteria.seedTime")
	if h.side == "lidarr" {
		g.PackMinutes = minutes("seedCriteria.discographySeedTime")
	} else {
		g.PackMinutes = minutes("seedCriteria.seasonPackSeedTime")
	}
	return sources.CleanSeedGoal(g)
}

// seedOrEmpty is the goal to store: an empty one clears what was stored.
func (p push) seedOrEmpty() *domain.SourceSeedGoal {
	if p.seed == nil {
		return &domain.SourceSeedGoal{}
	}
	return p.seed
}

// seedFieldOf is one seedCriteria field as stored, nil when unset.
func seedFieldOf(g *domain.SourceSeedGoal, name string) any {
	if g == nil {
		return nil
	}
	switch name {
	case "seedcriteria.seedratio":
		if g.Ratio != nil {
			return *g.Ratio
		}
	case "seedcriteria.seedtime":
		if g.Minutes != nil {
			return *g.Minutes
		}
	default:
		if g.PackMinutes != nil {
			return *g.PackMinutes
		}
	}
	return nil
}

func sameSeedGoal(a, b *domain.SourceSeedGoal) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	eqF := func(x, y *float64) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	eqI := func(x, y *int) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	return eqF(a.Ratio, b.Ratio) && eqI(a.Minutes, b.Minutes) && eqI(a.PackMinutes, b.PackMinutes)
}

// toFloat reads a number sent as a number or as text.
func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}
