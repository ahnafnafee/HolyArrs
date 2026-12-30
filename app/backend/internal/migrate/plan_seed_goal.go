package migrate

import (
	"math"
	"strconv"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// packSwitchSchema is the Sonarr database that brought the season pack switch.
const packSwitchSchema = 220

// The most a Source takes, a year and a ratio of 1000. They stand for "no
// limit" where an empty part would mean another goal.
const (
	noSeedLimit = 525600
	noSeedRatio = 1000
)

// seedGoalOf reads an old app's seeding goal for an indexer: what it uses for
// single files, and what it uses for season or discography packs. done has the
// settings read, in lower case: true for those carried over and those the old
// app leaves unused, false for those cut to the most a Source takes.
func seedGoalOf(kind Kind, schema int, settings map[string]any) (g *domain.SourceSeedGoal, done map[string]bool) {
	done = map[string]bool{}
	ratio := func(key string) *float64 {
		f, ok := seedNumber(anyKey(settings, key))
		if !ok {
			return nil
		}
		done[strings.ToLower(key)] = f <= noSeedRatio
		if f <= 0 {
			return nil
		}
		f = min(f, noSeedRatio)
		return &f
	}
	minutes := func(key string) *int {
		f, ok := seedNumber(anyKey(settings, key))
		if !ok {
			return nil
		}
		done[strings.ToLower(key)] = f <= noSeedLimit
		if f <= 0 {
			return nil
		}
		n := max(int(min(f, noSeedLimit)), 1)
		return &n
	}
	if kind == Prowlarr {
		one := domain.SeedGoal{Ratio: ratio("torrentBaseSettings.seedRatio"), Minutes: minutes("torrentBaseSettings.seedTime")}
		pack := one
		// Prowlarr gives its apps the normal time when packs have none.
		if m := minutes("torrentBaseSettings.packSeedTime"); m != nil {
			pack.Minutes = m
		}
		return joinSeedGoal(one, pack), done
	}
	one := domain.SeedGoal{Ratio: ratio("seedCriteria.seedRatio"), Minutes: minutes("seedCriteria.seedTime")}
	pack := one
	switch kind {
	case Lidarr:
		pack.Minutes = minutes("seedCriteria.discographySeedTime")
	case Sonarr:
		time, own := minutes("seedCriteria.seasonPackSeedTime"), ratio("seedCriteria.seasonPackSeedRatio")
		// Newer Sonarr has a switch for its own season pack goal; with it
		// off, packs get the normal one. A backup row can lack it, which is
		// off too. Older ones only have the time.
		on := anyKey(settings, "seedCriteria.seasonPackSeedGoal")
		done["seedcriteria.seasonpackseedgoal"] = true
		if f, ok := seedNumber(on); on == nil && schema < packSwitchSchema {
			pack.Minutes = time
		} else if !ok || f != 0 {
			pack = domain.SeedGoal{Ratio: own, Minutes: time}
		} else {
			done["seedcriteria.seasonpackseedratio"], done["seedcriteria.seasonpackseedtime"] = true, true
		}
	}
	return joinSeedGoal(one, pack), done
}

// joinSeedGoal is the Source's goal for these two.
func joinSeedGoal(one, pack domain.SeedGoal) *domain.SourceSeedGoal {
	g := domain.SourceSeedGoal{Ratio: one.Ratio, Minutes: one.Minutes,
		PackMinutes: packLimit(one.Minutes, pack.Minutes, noSeedLimit), PackRatio: packLimit(one.Ratio, pack.Ratio, noSeedRatio)}
	if g == (domain.SourceSeedGoal{}) {
		return nil
	}
	return &g
}

// packLimit is what a Source keeps for packs: nothing when they have the
// limit of single files, and no limit written out when they have none, as an
// empty one would take that of single files.
func packLimit[N int | float64](one, pack *N, none N) *N {
	if pack == nil && one != nil {
		pack = &none
	}
	if sameLimit(one, pack) {
		return nil
	}
	return pack
}

// splitSeedGoal is joinSeedGoal the other way round.
func splitSeedGoal(g *domain.SourceSeedGoal) (one, pack domain.SeedGoal) {
	if g == nil {
		return one, pack
	}
	one = domain.SeedGoal{Ratio: g.Ratio, Minutes: g.Minutes}
	pack = one
	if g.PackRatio != nil {
		pack.Ratio = g.PackRatio
	}
	if g.PackMinutes != nil {
		pack.Minutes = g.PackMinutes
	}
	return plainSeedGoal(one), plainSeedGoal(pack)
}

// plainSeedGoal leaves out a part that is no limit, but not both: a goal that
// is never met is a year, and no goal at all is empty.
func plainSeedGoal(g domain.SeedGoal) domain.SeedGoal {
	if noGoal(g) {
		return g
	}
	if g.Ratio != nil && *g.Ratio >= noSeedRatio {
		g.Ratio = nil
	}
	if g.Minutes != nil && *g.Minutes >= noSeedLimit {
		g.Minutes = nil
	}
	if noGoal(g) {
		year := noSeedLimit
		g.Minutes = &year
	}
	return g
}

func noGoal(g domain.SeedGoal) bool { return g.Ratio == nil && g.Minutes == nil }

// longerSeedGoal is the goal for one site two apps have: it ends no sooner
// than either. An app with no goal leaves the other's, as the goal is the
// site's own rule. An app that has no packs has no say in their goal.
func longerSeedGoal(a, b *domain.SourceSeedGoal, aPacks, bPacks bool) *domain.SourceSeedGoal {
	longer := func(x, y domain.SeedGoal) domain.SeedGoal {
		if noGoal(x) {
			return y
		}
		if noGoal(y) {
			return x
		}
		// Meeting either part ends the seeding, so a part only one of them
		// has can not stay.
		g := domain.SeedGoal{Ratio: larger(x.Ratio, y.Ratio), Minutes: larger(x.Minutes, y.Minutes)}
		if noGoal(g) {
			year := noSeedLimit
			g.Minutes = &year
		}
		return g
	}
	aOne, aPack := splitSeedGoal(a)
	bOne, bPack := splitSeedGoal(b)
	pack := longer(aPack, bPack)
	if aPacks && !bPacks {
		pack = aPack
	} else if bPacks && !aPacks {
		pack = bPack
	}
	return joinSeedGoal(longer(aOne, bOne), pack)
}

// sameSeedGoal compares what two goals do; packs only when they count.
func sameSeedGoal(a, b *domain.SourceSeedGoal, packs bool) bool {
	same := func(x, y domain.SeedGoal) bool { return sameLimit(x.Ratio, y.Ratio) && sameLimit(x.Minutes, y.Minutes) }
	aOne, aPack := splitSeedGoal(a)
	bOne, bPack := splitSeedGoal(b)
	return same(aOne, bOne) && (!packs || same(aPack, bPack))
}

// appSeedGoal is one app's own goal for a Source.
type appSeedGoal struct {
	kind       Kind
	from, name string
	goal       *domain.SourceSeedGoal
}

// mergeSeedGoals gives each Source that several apps have one goal, once all
// of them are read, and lists what it could not keep.
func (b *builder) mergeSeedGoals() {
	g := b.items[GroupSources]
	if g == nil {
		return
	}
	for _, it := range g.Items {
		if it.Source == nil || len(it.Source.seeds) == 0 {
			continue
		}
		first := it.Source.seeds[0]
		goal, packs := first.goal, first.kind != Radarr
		for _, x := range it.Source.seeds[1:] {
			has := x.kind != Radarr
			goal = longerSeedGoal(goal, x.goal, packs, has)
			packs = packs || has
		}
		it.Source.SeedGoal = goal
		for _, x := range it.Source.seeds {
			b.seedLeft(goal, x)
		}
	}
}

// seedLeft lists the parts of an app's goal that the goal of the merged
// Source could not keep, as the other app's goal has none.
func (b *builder) seedLeft(merged *domain.SourceSeedGoal, x appSeedGoal) {
	was, group, packTime := x.goal, "seedCriteria.", "seasonPackSeedTime"
	switch x.kind {
	case Prowlarr:
		group, packTime = "torrentBaseSettings.", "packSeedTime"
	case Lidarr:
		packTime = "discographySeedTime"
	}
	one, pack := splitSeedGoal(was)
	nowOne, nowPack := splitSeedGoal(merged)
	list := func(lost bool, key string) {
		if lost {
			b.not(GroupSources, x.from+"."+group+key, x.name+": "+group+key, "left out: another app seeds longer on this site, and this could end it too soon")
		}
	}
	time := func(was, now *int) bool {
		return was != nil && *was < noSeedLimit && (now == nil || *now >= noSeedLimit)
	}
	list(one.Ratio != nil && nowOne.Ratio == nil, "seedRatio")
	list(time(one.Minutes, nowOne.Minutes), "seedTime")
	list(was.PackRatio != nil && pack.Ratio != nil && nowPack.Ratio == nil, "seasonPackSeedRatio")
	list(was.PackMinutes != nil && time(pack.Minutes, nowPack.Minutes), packTime)
}

func sameLimit[N int | float64](a, b *N) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// larger is the larger of two limits; a missing one is no limit.
func larger[N int | float64](a, b *N) *N {
	if a == nil || b == nil {
		return nil
	}
	v := max(*a, *b)
	return &v
}

// seedNumber reads a number or its text; an empty or missing value is 0.
func seedNumber(v any) (float64, bool) {
	s := strings.TrimSpace(str(v))
	if n, ok := v.(int); ok {
		s = strconv.Itoa(n)
	}
	if s == "" {
		return 0, true
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f)
}

// flatSeedSettings copies the seeding goal and limits a backup keeps in a nested object
// to the dotted names the API gives it ("seedCriteria.seedRatio").
func flatSeedSettings(set map[string]any) {
	for _, group := range []string{"seedCriteria", "torrentBaseSettings", "baseSettings"} {
		m, _ := anyKey(set, group).(map[string]any)
		for k, v := range m {
			set[group+"."+k] = v
		}
	}
}
