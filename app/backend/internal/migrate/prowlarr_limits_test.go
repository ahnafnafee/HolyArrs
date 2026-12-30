package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Prowlarr's limits and sync profile reach the Source that is made, whether
// Prowlarr is read through its API or from a backup, which nests the same
// settings.
func TestProwlarrLimitsReachTheSource(t *testing.T) {
	key := "S3CR3T_PROWLARR"
	fields := func(kv ...any) []any {
		var out []any
		for i := 0; i < len(kv); i += 2 {
			out = append(out, map[string]any{"name": kv[i], "value": kv[i+1]})
		}
		return out
	}
	srv := fakeAPI(t, "X-Api-Key", key, map[string]any{
		"/api/v1/system/status": map[string]any{"appName": "Prowlarr", "version": "2.0.5"},
		"/api/v1/indexer": []any{
			map[string]any{"id": 1, "name": "News", "implementation": "Newznab", "protocol": "usenet", "enable": true, "priority": 25, "appProfileId": 2, "tags": []int{},
				"fields": fields("baseUrl", "https://news.example", "baseSettings.queryLimit", 100, "baseSettings.grabLimit", 20, "baseSettings.limitsUnit", 0)},
			map[string]any{"id": 2, "name": "Tracker", "implementation": "Torznab", "protocol": "torrent", "enable": true, "priority": 25, "appProfileId": 1, "tags": []int{},
				"fields": fields("baseUrl", "https://tracker.example", "baseSettings.queryLimit", 20000, "baseSettings.grabLimit", nil, "baseSettings.limitsUnit", 1,
					"torrentBaseSettings.appMinimumSeeders", 9)},
			map[string]any{"id": 3, "name": "Open", "implementation": "Torznab", "protocol": "torrent", "enable": true, "priority": 25, "appProfileId": 1, "tags": []int{},
				"fields": fields("baseUrl", "https://open.example", "baseSettings.queryLimit", nil, "baseSettings.grabLimit", nil, "baseSettings.limitsUnit", 0)},
		},
		"/api/v1/appprofile": []any{
			map[string]any{"id": 1, "name": "Standard", "enableRss": true, "enableAutomaticSearch": true, "enableInteractiveSearch": true, "minimumSeeders": 4},
			map[string]any{"id": 2, "name": "By hand", "enableRss": false, "enableAutomaticSearch": false, "enableInteractiveSearch": true, "minimumSeeders": 1}},
		"/api/v1/tag": []any{},
	})
	zp := filepath.Join(t.TempDir(), "prowlarr_backup.zip")
	makeZip(t, zp, map[string][]byte{"prowlarr.db": dbBytes(t,
		`CREATE TABLE VersionInfo (Version INTEGER)`, `INSERT INTO VersionInfo VALUES (40)`,
		`CREATE TABLE Indexers (Id INTEGER PRIMARY KEY, Name TEXT, Implementation TEXT, ConfigContract TEXT, Settings TEXT, Enable INTEGER, Priority INTEGER, Redirect INTEGER, Added TEXT, AppProfileId INTEGER, Tags TEXT)`,
		`INSERT INTO Indexers VALUES (1, 'News', 'Newznab', 'NewznabSettings', '{"baseUrl":"https://news.example","baseSettings":{"queryLimit":100,"grabLimit":20,"limitsUnit":0}}', 1, 25, 0, '2024', 2, '[]')`,
		`INSERT INTO Indexers VALUES (2, 'Tracker', 'Torznab', 'TorznabSettings', '{"baseUrl":"https://tracker.example","torrentBaseSettings":{"appMinimumSeeders":9},"baseSettings":{"queryLimit":20000,"limitsUnit":1}}', 1, 25, 0, '2024', 1, '[]')`,
		`INSERT INTO Indexers VALUES (3, 'Open', 'Torznab', 'TorznabSettings', '{"baseUrl":"https://open.example","torrentBaseSettings":{},"baseSettings":{"limitsUnit":0}}', 1, 25, 0, '2024', 1, '[]')`,
		`CREATE TABLE AppSyncProfiles (Id INTEGER PRIMARY KEY, Name TEXT, EnableRss INTEGER, EnableAutomaticSearch INTEGER, EnableInteractiveSearch INTEGER, MinimumSeeders INTEGER)`,
		`INSERT INTO AppSyncProfiles VALUES (1, 'Standard', 1, 1, 1, 4)`, `INSERT INTO AppSyncProfiles VALUES (2, 'By hand', 0, 0, 1, 1)`,
	)})
	all := domain.SourceUse{Feed: true, AutoSearch: true, HandSearch: true}
	want := map[string]struct {
		limits  domain.SourceLimits
		use     domain.SourceUse
		seeders int // 0: a usenet Source has none
	}{
		"News":    {domain.SourceLimits{SearchesPerWindow: 100, GrabsPerWindow: 20, WindowSeconds: 86400}, domain.SourceUse{HandSearch: true}, 0},
		"Tracker": {domain.SourceLimits{SearchesPerWindow: 10000, WindowSeconds: 3600}, all, 9}, // the most a Source takes, never no limit
		"Open":    {domain.SourceLimits{}, all, 4},
	}
	for name, s := range map[string]*Snapshot{"api": read(t, api(Prowlarr, srv.URL, key)), "backup": read(t, file(Prowlarr, zp))} {
		t.Run(name, func(t *testing.T) {
			p := BuildPlan([]Input{{Snap: s}}, Choices{})
			for _, n := range p.NotMoved {
				if low := strings.ToLower(n.From); strings.Contains(low, "basesettings") || strings.Contains(low, "app_profiles") {
					t.Errorf("listed as not imported: %+v", n)
				}
			}
			l := newMoveLab(t)
			for _, it := range p.Group(GroupSources).Items {
				if got, why := alreadyRun(t, l).one(GroupSources, it); got != ResCreated {
					t.Fatalf("%s: %s: %s", it.Name, got, why)
				}
			}
			made, err := database.Select[domain.Source](context.Background(), l.st.Read(), "sources", "1=1 ORDER BY id")
			if err != nil || len(made) != len(want) {
				t.Fatalf("%d Sources, %v", len(made), err)
			}
			for _, src := range made {
				w := want[src.Name]
				if src.Limits != w.limits || src.UseFor != w.use {
					t.Errorf("%s: limits %+v use %+v, want %+v %+v", src.Name, src.Limits, src.UseFor, w.limits, w.use)
				}
				if w.seeders > 0 && (src.MinSeeders == nil || *src.MinSeeders != w.seeders) {
					t.Errorf("%s: seeders %v, want %d", src.Name, src.MinSeeders, w.seeders)
				}
				if src.State != "disabled" {
					t.Errorf("%s: %s, want paused until the owner resumes it", src.Name, src.State)
				}
			}
		})
	}
}

// Two apps with the same feed become one Source, which keeps the limits
// whichever app is read first.
func TestProwlarrLimitsKeptWhenAppsShareASource(t *testing.T) {
	ix := func(name string, set map[string]any) Provider {
		set["baseUrl"] = "https://news.example"
		return Provider{ID: 1, Name: name, Kind: "Newznab", Protocol: "usenet", Enabled: true, Priority: 25, Settings: set}
	}
	pr := func(set map[string]any) *Snapshot {
		return &Snapshot{Kind: Prowlarr, Indexers: []Provider{ix("News", set)}}
	}
	limited := func() *Snapshot {
		return pr(map[string]any{"baseSettings.queryLimit": int64(100), "baseSettings.grabLimit": int64(20)})
	}
	sonarr := &Snapshot{Kind: Sonarr, Indexers: []Provider{ix("News", map[string]any{})}}
	for name, in := range map[string][]Input{
		"sonarr first":             {{1, sonarr}, {2, limited()}},
		"prowlarr first":           {{1, limited()}, {2, sonarr}},
		"unlimited prowlarr first": {{1, pr(map[string]any{})}, {2, limited()}},
	} {
		items := BuildPlan(in, Choices{}).Group(GroupSources).Items
		if len(items) != 1 {
			t.Fatalf("%s: %d Sources, want 1", name, len(items))
		}
		if l := items[0].Source.Limits; l == nil || *l != (domain.SourceLimits{SearchesPerWindow: 100, GrabsPerWindow: 20, WindowSeconds: 86400}) {
			t.Errorf("%s: limits %+v", name, l)
		}
	}
}

// A seeder number set in Sonarr stays when Prowlarr has only its default; one
// chosen in Prowlarr wins.
func TestProwlarrSeedersNextToSonarr(t *testing.T) {
	for _, c := range []struct {
		profile int64
		want    int
	}{{1, 5}, {4, 4}} {
		ix := func(set map[string]any) Provider {
			set["baseUrl"] = "https://tracker.example"
			return Provider{ID: 1, Name: "Tracker", Kind: "Torznab", Protocol: "torrent", Enabled: true, Priority: 25, Settings: set}
		}
		p := BuildPlan([]Input{
			{1, &Snapshot{Kind: Sonarr, Indexers: []Provider{ix(map[string]any{"minimumSeeders": int64(5)})}}},
			{2, &Snapshot{Kind: Prowlarr, Indexers: []Provider{ix(map[string]any{"link.appprofileid": int64(1)})},
				AppProfiles: []map[string]any{{"id": int64(1), "minimumseeders": c.profile}, {"id": int64(2), "minimumseeders": int64(1)}}}},
		}, Choices{})
		items := p.Group(GroupSources).Items
		if len(items) != 1 || items[0].Source.MinSeeders == nil || *items[0].Source.MinSeeders != c.want {
			t.Errorf("profile %d: %+v, want %d seeders", c.profile, items, c.want)
		}
		if _, listed := notMoved(p, "prowlarr app_profiles[0]"); listed {
			t.Error("a sync profile that came over is listed as left behind")
		}
		if _, listed := notMoved(p, "prowlarr app_profiles[1]"); !listed {
			t.Error("an unused sync profile is not listed")
		}
	}
}

// Odd values never fail an import and never turn into a wrong limit.
func TestSourceLimitsForOddValues(t *testing.T) {
	for _, c := range []struct {
		name string
		set  map[string]any
		want domain.SourceLimits
	}{
		{"nothing", map[string]any{}, domain.SourceLimits{}},
		{"zero", map[string]any{"baseSettings.queryLimit": int64(0)}, domain.SourceLimits{}},
		{"below zero", map[string]any{"baseSettings.queryLimit": int64(-5), "baseSettings.grabLimit": int64(7)}, domain.SourceLimits{GrabsPerWindow: 7, WindowSeconds: 86400}},
		{"words", map[string]any{"baseSettings.queryLimit": "many", "baseSettings.limitsUnit": "week"}, domain.SourceLimits{}},
		{"text", map[string]any{"BaseSettings.QueryLimit": "25", "baseSettings.limitsUnit": "Hour"}, domain.SourceLimits{SearchesPerWindow: 25, WindowSeconds: 3600}},
		{"huge", map[string]any{"baseSettings.queryLimit": int64(1 << 40), "baseSettings.grabLimit": int64(10001)}, domain.SourceLimits{SearchesPerWindow: 10000, GrabsPerWindow: 10000, WindowSeconds: 86400}},
	} {
		var got domain.SourceLimits
		if l := sourceLimitsFor(c.set); l != nil {
			got = *l
		}
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Someone who imported Prowlarr with an older version hears that importing
// again leaves their Sources without the limits, in the preview and after.
func TestImportSaysKeptSourceHasOtherLimits(t *testing.T) {
	const note = "; its limits or what it is used for differ from Prowlarr and stay as they are here"
	l := newMoveLab(t)
	ix := func(set map[string]any) Provider {
		set["baseUrl"], set["link.appprofileid"] = "https://news.example", int64(2)
		return Provider{ID: 1, Name: "News", Kind: "Newznab", Protocol: "usenet", Enabled: true, Priority: 25, Settings: set}
	}
	s := &Snapshot{Kind: Prowlarr, Indexers: []Provider{ix(map[string]any{"baseSettings.queryLimit": int64(25), "baseSettings.grabLimit": int64(5)})},
		AppProfiles: []map[string]any{{"id": int64(2), "enablerss": false, "enableautomaticsearch": false, "enableinteractivesearch": true}}}
	it := BuildPlan([]Input{{Snap: s}}, Choices{}).Group(GroupSources).Items[0]
	if got, why := alreadyRun(t, l).one(GroupSources, it); got != ResCreated {
		t.Fatalf("%s: %s", got, why)
	}
	set := func(q string) {
		t.Helper()
		if err := l.st.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
			t.Fatal(err)
		}
	}
	renamed := it
	renamed.Key, renamed.Name = "source:other", "Other name"
	check := func(name, want string) {
		t.Helper()
		for _, x := range []Item{it, renamed} {
			if got := alreadyRun(t, l).keptOwnLimits(x, ResAlready); got != want {
				t.Errorf("%s, %s: %q, want %q", name, x.Name, got, want)
			}
		}
	}
	if got := alreadyRun(t, l).keptOwnLimits(it, ResCreated); got != "" {
		t.Errorf("a new Source: %q", got)
	}
	check("the same", "")
	set(`UPDATE sources SET limits = json_set(limits, '$.gap_ms', 2000)`)
	check("a gap of the owner's own", "")
	set(`UPDATE sources SET limits = '{}'`)
	check("no limits, from an older version", note)
	set(`UPDATE sources SET limits = '{"searches_per_window":25,"grabs_per_window":5,"window_seconds":86400}', use_for = '{"feed":true,"auto_search":true,"hand_search":true}'`)
	check("used for more", note)
	fromSonarr := it
	fromSonarr.From = "sonarr indexers[0]"
	if got := alreadyRun(t, l).keptOwnLimits(fromSonarr, ResAlready); got != "" {
		t.Errorf("Sonarr: %q", got)
	}
}

// Limits and a seeding goal are kept in one place: neither replaces the other.
func TestProwlarrLimitsNextToSeedGoal(t *testing.T) {
	s := &Snapshot{Kind: Prowlarr, Indexers: []Provider{{ID: 1, Name: "Tracker", Kind: "Torznab", Protocol: "torrent", Enabled: true, Priority: 25,
		Settings: map[string]any{"baseUrl": "https://tracker.example", "baseSettings.queryLimit": int64(5), "baseSettings.limitsUnit": int64(1), "torrentBaseSettings.seedRatio": 1.5}}}}
	it := BuildPlan([]Input{{Snap: s}}, Choices{}).Group(GroupSources).Items[0]
	l := newMoveLab(t)
	if got, why := alreadyRun(t, l).one(GroupSources, it); got != ResCreated {
		t.Fatalf("%s: %s", got, why)
	}
	made, err := database.Select[domain.Source](context.Background(), l.st.Read(), "sources", "1=1")
	if err != nil || len(made) != 1 {
		t.Fatalf("%d Sources, %v", len(made), err)
	}
	if got := made[0].Limits; got.SearchesPerWindow != 5 || got.WindowSeconds != 3600 || got.SeedGoal == nil || got.SeedGoal.Ratio == nil || *got.SeedGoal.Ratio != 1.5 {
		t.Fatalf("limits %+v", got)
	}
	if got := alreadyRun(t, l).keptOwnLimits(it, ResAlready); got != "" {
		t.Errorf("the same Source: %q", got)
	}
}
