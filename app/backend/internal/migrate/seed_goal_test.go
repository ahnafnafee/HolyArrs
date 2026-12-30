package migrate

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func seedIndexer(name, base string, set map[string]any) Provider {
	all := map[string]any{"baseUrl": base}
	for k, v := range set {
		all[k] = v
	}
	return Provider{Name: name, Kind: "Torznab", Enabled: true, Priority: 25, Protocol: "torrent", Settings: all}
}

func goalText(g *domain.SourceSeedGoal) string {
	b, _ := json.Marshal(g)
	return string(b)
}

func TestSeedGoalComesOver(t *testing.T) {
	for _, c := range []struct {
		name string
		kind Kind
		set  map[string]any
		want string
		left string // settings listed as not moved
	}{
		{"radarr", Radarr, map[string]any{"seedCriteria.seedRatio": 1.5, "seedCriteria.seedTime": int64(4320)}, `{"ratio":1.5,"minutes":4320}`, ""},
		{"text numbers", Radarr, map[string]any{"seedCriteria.seedRatio": "2", "seedCriteria.seedTime": "60"}, `{"ratio":2,"minutes":60}`, ""},
		{"whole ratio", Radarr, map[string]any{"seedCriteria.seedRatio": int64(2)}, `{"ratio":2}`, ""},
		{"unset", Radarr, map[string]any{"seedCriteria.seedRatio": "", "seedCriteria.seedTime": int64(0)}, `null`, ""},
		{"below zero", Radarr, map[string]any{"seedCriteria.seedRatio": -1.0, "seedCriteria.seedTime": int64(-5)}, `null`, ""},
		{"not a number", Radarr, map[string]any{"seedCriteria.seedRatio": "lots", "seedCriteria.seedTime": int64(60)}, `{"minutes":60}`, "seedCriteria.seedRatio"},
		{"over the longest", Radarr, map[string]any{"seedCriteria.seedRatio": 5000.0, "seedCriteria.seedTime": int64(1000000)}, `{"ratio":1000,"minutes":525600}`, "seedCriteria.seedRatio,seedCriteria.seedTime"},
		// Older Sonarr and Lidarr: packs share the ratio and have their own time.
		{"older sonarr", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.seasonPackSeedTime": int64(120)}, `{"minutes":60,"pack_minutes":120}`, ""},
		{"older sonarr, no pack time", Sonarr, map[string]any{"seedCriteria.seedRatio": 1.0, "seedCriteria.seedTime": int64(60)}, `{"ratio":1,"minutes":60,"pack_minutes":525600}`, ""},
		{"older sonarr, only a time", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60)}, `{"minutes":60,"pack_minutes":525600}`, ""},
		{"lidarr", Lidarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.discographySeedTime": int64(240)}, `{"minutes":60,"pack_minutes":240}`, ""},
		{"lidarr, no discography time", Lidarr, map[string]any{"seedCriteria.seedRatio": 1.0, "seedCriteria.seedTime": int64(60)}, `{"ratio":1,"minutes":60,"pack_minutes":525600}`, ""},
		{"lidarr, only a time", Lidarr, map[string]any{"seedCriteria.seedTime": int64(60)}, `{"minutes":60,"pack_minutes":525600}`, ""},
		{"lidarr, only a ratio", Lidarr, map[string]any{"seedCriteria.seedRatio": 1.0}, `{"ratio":1}`, ""},
		// Newer Sonarr: a switch gives packs a ratio and a time of their own.
		{"sonarr packs on", Sonarr, map[string]any{"seedCriteria.seedRatio": 1.0, "seedCriteria.seasonPackSeedGoal": int64(1), "seedCriteria.seasonPackSeedTime": int64(10080), "seedCriteria.seasonPackSeedRatio": 3.0}, `{"ratio":1,"pack_minutes":10080,"pack_ratio":3}`, ""},
		{"sonarr pack ratio lower", Sonarr, map[string]any{"seedCriteria.seedRatio": 3.0, "seedCriteria.seasonPackSeedGoal": int64(1), "seedCriteria.seasonPackSeedRatio": 1.0}, `{"ratio":3,"pack_ratio":1}`, ""},
		{"sonarr pack with only a ratio", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.seasonPackSeedGoal": int64(1), "seedCriteria.seasonPackSeedRatio": 3.0}, `{"minutes":60,"pack_minutes":525600,"pack_ratio":3}`, ""},
		{"sonarr pack with only a time", Sonarr, map[string]any{"seedCriteria.seedRatio": 1.0, "seedCriteria.seasonPackSeedGoal": int64(1), "seedCriteria.seasonPackSeedTime": int64(120)}, `{"ratio":1,"pack_minutes":120,"pack_ratio":1000}`, ""},
		{"sonarr packs on and empty", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.seasonPackSeedGoal": int64(1)}, `{"minutes":60,"pack_minutes":525600}`, ""},
		{"sonarr with only a pack goal", Sonarr, map[string]any{"seedCriteria.seasonPackSeedGoal": int64(1), "seedCriteria.seasonPackSeedRatio": 1.0, "seedCriteria.seasonPackSeedTime": int64(120)}, `{"pack_minutes":120,"pack_ratio":1}`, ""},
		{"sonarr packs off", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.seasonPackSeedGoal": int64(0), "seedCriteria.seasonPackSeedTime": int64(120), "seedCriteria.seasonPackSeedRatio": 3.0}, `{"minutes":60}`, ""},
		{"sonarr packs off, a long unused time", Sonarr, map[string]any{"seedCriteria.seedTime": int64(60), "seedCriteria.seasonPackSeedGoal": int64(0), "seedCriteria.seasonPackSeedTime": int64(1000000)}, `{"minutes":60}`, ""},
		{"sonarr on, nothing set", Sonarr, map[string]any{"seedCriteria.seasonPackSeedGoal": int64(1)}, `null`, ""},
		// Prowlarr sends its apps the normal time for packs without one.
		{"prowlarr", Prowlarr, map[string]any{"torrentBaseSettings.seedRatio": 1.0, "torrentBaseSettings.seedTime": int64(90), "torrentBaseSettings.packSeedTime": int64(180)}, `{"ratio":1,"minutes":90,"pack_minutes":180}`, ""},
		{"prowlarr, no pack time", Prowlarr, map[string]any{"torrentBaseSettings.seedTime": int64(90)}, `{"minutes":90}`, ""},
		{"prowlarr with only a pack time", Prowlarr, map[string]any{"torrentBaseSettings.packSeedTime": int64(90)}, `{"pack_minutes":90}`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := BuildPlan([]Input{{1, &Snapshot{Kind: c.kind, Indexers: []Provider{seedIndexer("Site", "http://site.example/api", c.set)}}}}, Choices{})
			if got := goalText(item(t, p, GroupSources, "source:site").Source.SeedGoal); got != c.want {
				t.Errorf("goal %s, want %s", got, c.want)
			}
			var left []string
			for _, n := range p.NotMoved {
				if i := strings.LastIndex(n.What, ": "); i >= 0 && strings.Contains(strings.ToLower(n.What), "seed") {
					left = append(left, n.What[i+2:])
				}
			}
			slices.Sort(left)
			if got := strings.Join(left, ","); got != c.left {
				t.Errorf("left behind %q, want %q", got, c.left)
			}
		})
	}
}

// A usenet indexer has no seeding goal.
func TestSeedGoalOnlyForTorrents(t *testing.T) {
	ix := seedIndexer("Site", "http://site.example/api", map[string]any{"seedCriteria.seedRatio": 1.5})
	ix.Kind, ix.Protocol = "Newznab", "usenet"
	p := BuildPlan([]Input{{1, &Snapshot{Kind: Radarr, Indexers: []Provider{ix}}}}, Choices{})
	if g := item(t, p, GroupSources, "source:site").Source.SeedGoal; g != nil {
		t.Fatalf("goal %s", goalText(g))
	}
}

// One site in two apps keeps the goal that seeds longer. Meeting either part
// ends the seeding, so a part one app leaves unset is not taken from the
// other, and is listed. Radarr has no packs, so it has no say in their goal.
func TestSeedGoalOfOneSiteInTwoApps(t *testing.T) {
	set := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out["seedCriteria."+kv[i].(string)] = kv[i+1]
		}
		return out
	}
	for _, c := range []struct {
		name       string
		other      Kind
		sonarr, ot map[string]any
		want, left string
	}{
		{"the larger", Radarr, set("seedRatio", 1.0, "seedTime", 600), set("seedRatio", 2.0, "seedTime", 60), `{"ratio":2,"minutes":600,"pack_minutes":525600,"pack_ratio":1}`, ""},
		{"only one has a goal", Radarr, set(), set("seedRatio", 2.0), `{"ratio":2}`, ""},
		{"a shared part", Radarr, set("seedRatio", 2.0), set("seedRatio", 1.0, "seedTime", 60), `{"ratio":2}`, "radarr seedTime"},
		{"nothing shared", Radarr, set("seedRatio", 1.0), set("seedTime", 60), `{"minutes":525600,"pack_ratio":1}`, "radarr seedTime,sonarr seedRatio"},
		{"one only for packs", Radarr, set("seasonPackSeedGoal", 1, "seasonPackSeedRatio", 3.0), set("seedRatio", 1.0), `{"ratio":1,"pack_ratio":3}`, ""},
		{"packs of their own", Radarr, set("seedTime", 60, "seasonPackSeedGoal", 1, "seasonPackSeedRatio", 3.0), set("seedTime", 60), `{"minutes":60,"pack_minutes":525600,"pack_ratio":3}`, ""},
		{"packs in both", Lidarr, set("seedTime", 60, "seasonPackSeedTime", 120), set("seedTime", 60, "discographySeedTime", 240), `{"minutes":60,"pack_minutes":240}`, ""},
		{"packs that share nothing", Lidarr, set("seedTime", 60, "seasonPackSeedGoal", 1, "seasonPackSeedRatio", 3.0), set("seedTime", 60, "discographySeedTime", 240), `{"minutes":60,"pack_minutes":525600}`, "lidarr discographySeedTime,sonarr seasonPackSeedRatio"},
	} {
		so := &Snapshot{Kind: Sonarr, Indexers: []Provider{seedIndexer("Site", "http://site.example/api", c.sonarr)}}
		ot := &Snapshot{Kind: c.other, Indexers: []Provider{seedIndexer("Site", "http://site.example/api", c.ot)}}
		for _, in := range [][]Input{{{1, so}, {2, ot}}, {{2, ot}, {1, so}}} {
			p := BuildPlan(in, Choices{})
			if got := goalText(item(t, p, GroupSources, "source:site").Source.SeedGoal); got != c.want {
				t.Errorf("%s: %s, want %s", c.name, got, c.want)
			}
			var left []string
			for _, n := range p.NotMoved {
				if _, k, ok := strings.Cut(n.What, "seedCriteria."); ok {
					left = append(left, appOf(n.From)+" "+k)
				}
			}
			slices.Sort(left)
			if got := strings.Join(left, ","); got != c.left {
				t.Errorf("%s: left behind %q, want %q", c.name, got, c.left)
			}
		}
	}
}

// With three apps, in any order, the goal is the same and each line names the
// app that had the limit.
func TestSeedGoalOfOneSiteInThreeApps(t *testing.T) {
	type app struct {
		kind Kind
		set  map[string]any
	}
	const time, ratio, packRatio = "seedCriteria.seedTime", "seedCriteria.seedRatio", "seedCriteria.seasonPackSeedRatio"
	for _, c := range []struct {
		apps       [3]app
		want, left string
	}{
		{[3]app{{Sonarr, nil}, {Radarr, map[string]any{time: 60}}, {Lidarr, map[string]any{ratio: 1.0}}}, `{"minutes":525600,"pack_ratio":1}`, "lidarr seedCriteria.seedRatio,radarr seedCriteria.seedTime"},
		{[3]app{{Radarr, map[string]any{time: 60}}, {Sonarr, map[string]any{time: 60, "seedCriteria.seasonPackSeedGoal": 1, packRatio: 3.0}}, {Lidarr, map[string]any{time: 60, "seedCriteria.discographySeedTime": 240}}},
			`{"minutes":60,"pack_minutes":525600}`, "lidarr seedCriteria.discographySeedTime,sonarr seedCriteria.seasonPackSeedRatio"},
		{[3]app{{Prowlarr, map[string]any{"torrentBaseSettings.seedTime": 90, "torrentBaseSettings.packSeedTime": 180}}, {Sonarr, map[string]any{time: 90, "seedCriteria.seasonPackSeedTime": 180}}, {Radarr, map[string]any{time: 90}}},
			`{"minutes":90,"pack_minutes":180}`, ""},
		// Prowlarr's own indexer takes the place of its copies, in any order.
		{[3]app{{Prowlarr, map[string]any{"torrentBaseSettings.seedRatio": 2.0, "torrentBaseSettings.packSeedTime": 180}}, {Sonarr, map[string]any{time: 90}}, {Radarr, map[string]any{ratio: 1.0, time: 90}}},
			`{"minutes":525600}`, "prowlarr torrentBaseSettings.packSeedTime,prowlarr torrentBaseSettings.seedRatio,radarr seedCriteria.seedRatio,radarr seedCriteria.seedTime,sonarr seedCriteria.seedTime"},
	} {
		for _, o := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			var in []Input
			for i, k := range o {
				in = append(in, Input{int64(i + 1), &Snapshot{Kind: c.apps[k].kind, Indexers: []Provider{seedIndexer("Site", "http://site.example/api", c.apps[k].set)}}})
			}
			p := BuildPlan(in, Choices{})
			if got := goalText(item(t, p, GroupSources, "source:site").Source.SeedGoal); got != c.want {
				t.Errorf("%v: %s, want %s", o, got, c.want)
			}
			var left []string
			for _, n := range p.NotMoved {
				if i := strings.LastIndex(n.What, ": "); i >= 0 && strings.Contains(strings.ToLower(n.What), "seed") {
					left = append(left, appOf(n.From)+" "+n.What[i+2:])
				}
			}
			slices.Sort(left)
			if got := strings.Join(left, ","); got != c.left {
				t.Errorf("%v: left behind %q, want %q", o, got, c.left)
			}
		}
	}
}

// A backup row of a Sonarr that has the season pack switch can lack it: the
// switch is off then, and packs get the normal goal.
func TestSeedGoalOfASonarrBackupWithoutTheSwitch(t *testing.T) {
	for schema, want := range map[int]string{0: `{"minutes":60,"pack_minutes":525600}`, 219: `{"minutes":60,"pack_minutes":525600}`, 220: `{"minutes":60}`} {
		ix := seedIndexer("Site", "http://site.example/api", map[string]any{"seedCriteria.seedTime": 60})
		p := BuildPlan([]Input{{1, &Snapshot{Kind: Sonarr, Schema: schema, Indexers: []Provider{ix}}}}, Choices{})
		if got := goalText(item(t, p, GroupSources, "source:site").Source.SeedGoal); got != want {
			t.Errorf("schema %d: %s, want %s", schema, got, want)
		}
	}
}

// A backup keeps the goal in a nested object, the API in dotted names.
func TestSeedGoalFromABackupRow(t *testing.T) {
	for _, c := range []struct{ kind, set, want string }{
		{"radarr", `{"baseUrl":"http://site.example/api","seedCriteria":{"seedRatio":1.5,"seedTime":60}}`, `{"ratio":1.5,"minutes":60}`},
		{"prowlarr", `{"baseUrl":"http://site.example/api","torrentBaseSettings":{"seedRatio":1.5,"packSeedTime":90}}`, `{"ratio":1.5,"pack_minutes":90}`},
	} {
		ix := provider(map[string]any{"id": int64(1), "name": "Site", "implementation": "Torznab", "protocol": int64(2), "settings": c.set}, func(any) []string { return nil })
		p := BuildPlan([]Input{{1, &Snapshot{Kind: Kind(c.kind), Indexers: []Provider{ix}}}}, Choices{})
		if got := goalText(item(t, p, GroupSources, "source:site").Source.SeedGoal); got != c.want {
			t.Errorf("%s: %s, want %s", c.kind, got, c.want)
		}
	}
}

// The goal is stored on the Source the import makes.
func TestSeedGoalIsStored(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Indexers[0].Settings["seedCriteria.seedRatio"] = 1.5
		radarr.Indexers[0].Settings["seedCriteria.seedTime"] = int64(60)
	})
	if mv := l.move(t, Choices{}); mv.State != "done" {
		t.Fatalf("move %+v", mv)
	}
	if n := l.count(t, "SELECT count(*) FROM sources WHERE name = 'Nyaa' AND json_extract(limits, '$.seed_goal.ratio') = 1.5 AND json_extract(limits, '$.seed_goal.minutes') = 60"); n != 1 {
		t.Fatal("the seeding goal was not stored")
	}
}

// A merged goal never ends sooner than any app's own, for episodes and for
// packs, whatever the order of the apps. It is checked the way the Downloaders
// use it: the first limit met ends the seeding.
func TestLongerSeedGoalAnyOrder(t *testing.T) {
	r := func(f float64) *float64 { return &f }
	m := func(n int) *int { return &n }
	all := []*domain.SourceSeedGoal{nil, {Ratio: r(2), Minutes: m(10)}, {Ratio: r(1)}, {Minutes: m(100)}, {Ratio: r(3), PackMinutes: m(50)}, {Minutes: m(20), PackMinutes: m(500)},
		{Ratio: r(1), PackRatio: r(3)}, {Minutes: m(60), PackMinutes: m(noSeedLimit), PackRatio: r(2)}, {PackMinutes: m(5), PackRatio: r(1)}, {Ratio: r(1), PackMinutes: m(120), PackRatio: r(noSeedRatio)}, {Minutes: m(60), PackMinutes: m(noSeedLimit)}}
	longer := func(a, b *domain.SourceSeedGoal) *domain.SourceSeedGoal { return longerSeedGoal(a, b, true, true) }
	// ends says whether seeding ends at this ratio and time; ok is false without a goal.
	ends := func(g *domain.SourceSeedGoal, pack bool, ratio float64, minutes int) (end, ok bool) {
		if g == nil {
			return false, false
		}
		gr, gm := g.Ratio, g.Minutes
		if pack && g.PackRatio != nil {
			gr = g.PackRatio
		}
		if pack && g.PackMinutes != nil {
			gm = g.PackMinutes
		}
		return gr != nil && ratio >= *gr || gm != nil && minutes >= *gm, gr != nil || gm != nil
	}
	for _, a := range all {
		for _, b := range all {
			for _, c := range all {
				out := longer(longer(a, b), c)
				for _, other := range []*domain.SourceSeedGoal{longer(longer(c, b), a), longer(longer(a, c), b)} {
					if goalText(other) != goalText(out) {
						t.Fatalf("%s %s %s: %s or %s", goalText(a), goalText(b), goalText(c), goalText(out), goalText(other))
					}
				}
				for _, g := range []*domain.SourceSeedGoal{a, b, c} {
					for _, pack := range []bool{false, true} {
						for _, ratio := range []float64{0, 1, 2, 3, 999} {
							for _, minutes := range []int{1, 5, 10, 20, 50, 60, 100, 120, 500, 525599} {
								now, _ := ends(out, pack, ratio, minutes)
								was, had := ends(g, pack, ratio, minutes)
								if now && had && !was {
									t.Fatalf("%s ends sooner than %s (pack %v, ratio %v, %d minutes)", goalText(out), goalText(g), pack, ratio, minutes)
								}
							}
						}
					}
				}
			}
		}
	}
}
