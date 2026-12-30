package migrate

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// A Source that is here keeps its seeding goal. When the old app's goal is
// another one, the line says it was not brought over, in the preview too.
func TestImportSaysSeedGoalOfKeptSourceIsNotChanged(t *testing.T) {
	const note = "; the old app's seeding goal is not brought over"
	ratio, other, minutes, pack := 2.0, 1.0, 60, 90
	goal := &domain.SourceSeedGoal{Ratio: &ratio, Minutes: &minutes}
	indexer := func(key, name, url string, g *domain.SourceSeedGoal) Item {
		return Item{Key: "source:" + key, Name: name, Source: &SourcePlan{Format: "torznab", Protocol: "torrent", URL: url, Priority: 25, SeedGoal: g}}
	}
	for _, have := range []struct {
		name    string
		goal    *domain.SourceSeedGoal
		differs bool
	}{
		{"no goal", nil, true},
		{"another ratio", &domain.SourceSeedGoal{Ratio: &other, Minutes: &minutes}, true},
		{"no time", &domain.SourceSeedGoal{Ratio: &ratio}, true},
		{"another pack time only", &domain.SourceSeedGoal{Ratio: &ratio, Minutes: &minutes, PackMinutes: &pack}, true},
		{"the same goal", goal, false},
		{"the same, with the pack time written out", &domain.SourceSeedGoal{Ratio: &ratio, Minutes: &minutes, PackMinutes: &minutes}, false},
	} {
		t.Run(have.name, func(t *testing.T) {
			l := newMoveLab(t)
			first := indexer("site", "Site", "https://site.example/api", have.goal)
			if got, why := alreadyRun(t, l).one(GroupSources, first); got != ResCreated {
				t.Fatalf("first %s: %s", got, why)
			}
			suffix := ""
			if have.differs {
				suffix = note
			}
			same := indexer("copy", "Site (Prowlarr)", "http://other.example/api", goal)
			for _, c := range []struct {
				it   Item
				want string
			}{
				{indexer("site", "Site", "https://site.example/api", goal), "imported before"},
				{indexer("a", "site", "https://else.example/api", goal), "a Source with this name is here"},
				{indexer("b", "Tracker", "https://site.example/api/", goal), "a Source at this address is already there, kept"},
				{same, "the same as Site, a Source that is here"},
			} {
				for _, dry := range []bool{true, false} {
					r := alreadyRun(t, l)
					r.dry = dry
					if got, why := r.one(GroupSources, c.it); got != ResAlready || why != c.want+suffix {
						t.Errorf("dry %v: %s: %q, want %q", dry, got, why, c.want+suffix)
					}
				}
			}
			// An old app without a goal has nothing to lose.
			none := indexer("b", "Tracker", "https://site.example/api", nil)
			if _, why := alreadyRun(t, l).one(GroupSources, none); why != "a Source at this address is already there, kept" {
				t.Errorf("no goal in the old app: %q", why)
			}
			want := 0
			if have.goal != nil {
				want = 1
			}
			if n := l.count(t, "SELECT count(*) FROM sources"); n != 1 {
				t.Fatalf("Sources: %d, want 1", n)
			}
			if n := l.count(t, "SELECT count(*) FROM sources WHERE json_extract(limits, '$.seed_goal') IS NOT NULL"); n != want {
				t.Fatal("the kept Source's goal was changed")
			}
			if have.goal != nil && have.goal.Ratio != nil {
				if n := l.count(t, "SELECT count(*) FROM sources WHERE json_extract(limits, '$.seed_goal.ratio') = ?", *have.goal.Ratio); n != 1 {
					t.Fatal("the kept Source's ratio was changed")
				}
			}
		})
	}
}

// Radarr has no pack goal, so after Sonarr, or after both at once, only the
// goal it can set counts. Sonarr's pack time counts for Sonarr.
func TestImportSeedGoalOfRadarrAfterSonarr(t *testing.T) {
	const note = "imported before; the old app's seeding goal is not brought over"
	app := func(kind Kind, minutes, pack int64) Input {
		set := map[string]any{"seedCriteria.seedTime": minutes}
		if pack > 0 {
			set["seedCriteria.seasonPackSeedTime"] = pack
		}
		ids := map[Kind]int64{Sonarr: 1, Radarr: 2}
		return Input{ids[kind], &Snapshot{Kind: kind, Indexers: []Provider{seedIndexer("Site", "http://site.example/api", set)}}}
	}
	read := func(in ...Input) Item {
		return item(t, BuildPlan(in, Choices{}), GroupSources, "source:site")
	}
	sonarr, radarr := app(Sonarr, 4320, 14400), app(Radarr, 4320, 0)
	for _, first := range [][]Input{{sonarr}, {sonarr, radarr}, {radarr, sonarr}} {
		l := newMoveLab(t)
		if got, why := alreadyRun(t, l).one(GroupSources, read(first...)); got != ResCreated {
			t.Fatalf("first %s: %s", got, why)
		}
		for _, c := range []struct {
			name string
			in   Input
			want string
		}{
			{"Radarr, the same time", radarr, "imported before"},
			{"Radarr, another time", app(Radarr, 60, 0), note},
			{"Sonarr, the same", sonarr, "imported before"},
			{"Sonarr, another pack time", app(Sonarr, 4320, 20000), note},
			{"Sonarr, no pack time", app(Sonarr, 4320, 0), note},
		} {
			if _, why := alreadyRun(t, l).one(GroupSources, read(c.in)); why != c.want {
				t.Errorf("after %d apps: %s: %q, want %q", len(first), c.name, why, c.want)
			}
		}
	}
}

// A usenet Source that only shares the name has no seeding goal to speak of.
func TestImportSeedGoalNotSaidForUsenetSource(t *testing.T) {
	l := newMoveLab(t)
	ratio := 2.0
	usenet := Item{Key: "source:site", Name: "Site", Source: &SourcePlan{Format: "newznab", Protocol: "usenet", URL: "https://news.example/api", Priority: 25}}
	if got, why := alreadyRun(t, l).one(GroupSources, usenet); got != ResCreated {
		t.Fatalf("first %s: %s", got, why)
	}
	for key, want := range map[string]string{"site": "imported before", "other": "a Source with this name is here"} {
		it := Item{Key: "source:" + key, Name: "Site", Source: &SourcePlan{Format: "torznab", Protocol: "torrent", URL: "https://site.example/api", Priority: 25, SeedGoal: &domain.SourceSeedGoal{Ratio: &ratio}}}
		if _, why := alreadyRun(t, l).one(GroupSources, it); why != want {
			t.Errorf("%q, want %q", why, want)
		}
	}
}

// The preview and the import of a whole move write the same line.
func TestImportSeedGoalLineInPreviewAndImport(t *testing.T) {
	const want = "a Source with this name is here; the old app's seeding goal is not brought over"
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) { radarr.Indexers[0].Settings["seedCriteria.seedRatio"] = 1.5 })
	ctx := context.Background()
	by := domain.Actor{Kind: "user", ID: 1}
	local := false
	in := sources.Input{Name: "Nyaa", Format: "torznab", Protocol: "torrent", URL: "https://site.example/api", Kinds: []string{"movie"}, AllowLocal: &local}
	if _, err := sources.Add(ctx, l.st, l.mv.Secrets, in, by, func(*sql.Tx, int64) error { return nil }); err != nil {
		t.Fatal(err)
	}
	line := func(rep *Report) string {
		for _, x := range rep.Lines {
			if x.Group == GroupSources {
				return x.Detail
			}
		}
		return "no Source line"
	}
	if got := line(l.mv.DryCheck(ctx, l.plan(t), by, nil)); got != want {
		t.Errorf("preview %q", got)
	}
	mv := l.move(t, Choices{})
	if mv.State != "done" || mv.Report == nil {
		t.Fatalf("move %+v", mv)
	}
	if got := line(mv.Report); got != want {
		t.Errorf("import %q", got)
	}
}
