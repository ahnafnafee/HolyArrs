package migrate

import (
	"context"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// TestUnmonitorDeletedIsRead: the "unmonitor deleted" switch is read from
// /config/mediamanagement or from a backup's Config table.
func TestUnmonitorDeletedIsRead(t *testing.T) {
	u, key := radarrAPIWith(t, map[string]any{"/api/v3/config/mediamanagement": map[string]any{"id": 1, "autoUnmonitorPreviouslyDownloadedMovies": true}})
	if s := read(t, api(Radarr, u, key)); s.Settings["unkeep_deleted"] != true {
		t.Fatalf("radarr api %+v", s.Settings)
	}
	u, key = sonarrAPIWith(t, false, map[string]any{"/api/v3/config/mediamanagement": map[string]any{"id": 1, "autoUnmonitorPreviouslyDownloadedEpisodes": false}})
	if s := read(t, api(Sonarr, u, key)); s.Settings["unkeep_deleted"] != false {
		t.Fatalf("sonarr api %+v", s.Settings)
	}
	p := filepath.Join(t.TempDir(), "sonarr.db")
	makeDB(t, p, append(sonarrDB(false), `CREATE TABLE Config (Id INTEGER PRIMARY KEY, Key TEXT, Value TEXT)`,
		`INSERT INTO Config VALUES (1, 'autounmonitorpreviouslydownloadedepisodes', 'True')`)...)
	if s := read(t, file(Sonarr, p)); s.Settings["unkeep_deleted"] != true {
		t.Fatalf("sonarr backup %+v", s.Settings)
	}
}

// TestUnmonitorDeletedPlan: a switch that is on becomes a Naming item for
// its kind; off matches this server's default and is only mapped.
func TestUnmonitorDeletedPlan(t *testing.T) {
	on := &Snapshot{Kind: Sonarr, Settings: map[string]any{"unkeep_deleted": true}}
	off := &Snapshot{Kind: Radarr, Settings: map[string]any{"unkeep_deleted": false}}
	p := BuildPlan([]Input{{1, on}, {2, off}}, Choices{})
	var rules []Item // the names choice items sit in this group too
	for _, it := range p.Group(GroupNaming).Items {
		if it.FileRules != nil {
			rules = append(rules, it)
		}
	}
	if len(rules) != 1 || *rules[0].FileRules != (FileRulesPlan{Kind: "show", UnkeepDeleted: true}) {
		t.Fatalf("items %+v", rules)
	}
	if !accounted(p, "radarr settings.unkeep_deleted") {
		t.Fatal("radarr's off switch is not accounted for")
	}
	for _, n := range p.NotMoved {
		if n.What == "unkeep_deleted" {
			t.Fatalf("listed as not moved: %+v", n)
		}
	}
}

// TestMoveSetsUnkeepDeleted: the move turns the switch on and undo puts it
// back; a switch changed by hand since stays.
func TestMoveSetsUnkeepDeleted(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Settings = map[string]any{"unkeep_deleted": true}
	})
	ctx := context.Background()
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, "file_rules:unkeep_deleted:movie"); got.Result != ResChanged {
		t.Fatalf("line %+v", got)
	}
	r, _ := importer.ReadFileRules(ctx, l.st.Read())
	if !r.UnkeepDeletedMovies || r.UnkeepDeletedEpisodes {
		t.Fatalf("rules %+v", r)
	}
	if u := l.undo(t, mv.ID); lineOf(t, u.Report, "file_rules:unkeep_deleted:movie").Result != ResRemoved {
		t.Fatalf("undo %+v", u.Report)
	}
	if r, _ := importer.ReadFileRules(ctx, l.st.Read()); r.UnkeepDeletedMovies {
		t.Fatal("undo left the switch on")
	}
}

// A server set to look for deleted movies again still takes the old app's
// choice, and undo gives the earlier one back.
func TestMoveOverLookAgain(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Settings = map[string]any{"unkeep_deleted": true}
	})
	ctx := context.Background()
	was := importer.DefaultFileRules()
	was.LookAgainDeletedMovies = true
	if err := importer.SaveFileRules(ctx, l.st, was, domain.System); err != nil {
		t.Fatal(err)
	}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, "file_rules:unkeep_deleted:movie"); got.Result != ResChanged {
		t.Fatalf("line %+v", got)
	}
	if r, _ := importer.ReadFileRules(ctx, l.st.Read()); !r.UnkeepDeletedMovies || r.LookAgainDeletedMovies {
		t.Fatalf("rules %+v", r)
	}
	l.undo(t, mv.ID)
	if r, _ := importer.ReadFileRules(ctx, l.st.Read()); r.UnkeepDeletedMovies || !r.LookAgainDeletedMovies {
		t.Fatalf("after undo %+v", r)
	}
}

// TestPropersAndRepacksCarriedOver verifies downloadPropersAndRepacks is read
// from /config/mediamanagement and backup Config tables, and mapped onto
// imported Pick rules' proper_policy.mode.
func TestPropersAndRepacksCarriedOver(t *testing.T) {
	u, key := radarrAPIWith(t, map[string]any{"/api/v3/config/mediamanagement": map[string]any{
		"id": 1, "downloadPropersAndRepacks": "doNotPrefer",
	}})
	if s := read(t, api(Radarr, u, key)); s.Settings["download_propers_and_repacks"] != "doNotPrefer" {
		t.Fatalf("radarr api settings = %+v", s.Settings)
	}

	p := filepath.Join(t.TempDir(), "sonarr.db")
	makeDB(t, p, append(sonarrDB(false),
		`CREATE TABLE Config (Id INTEGER PRIMARY KEY, Key TEXT, Value TEXT)`,
		`INSERT INTO Config VALUES (1, 'autounmonitorpreviouslydownloadedepisodes', 'True')`,
		`INSERT INTO Config VALUES (2, 'downloadpropersandrepacks', 'doNotUpgrade')`,
	)...)
	snap := read(t, file(Sonarr, p))
	if snap.Settings["unkeep_deleted"] != true || snap.Settings["download_propers_and_repacks"] != "doNotUpgrade" {
		t.Fatalf("sonarr backup settings = %+v", snap.Settings)
	}

	radarr := &Snapshot{
		Kind:     Radarr,
		Address:  "http://radarr.local",
		Settings: map[string]any{"download_propers_and_repacks": "doNotPrefer"},
		QualityProfiles: []Profile{{
			ID: 1, Name: "HD", Qualities: []string{"WEBDL-1080p", "Bluray-1080p"},
			CutoffQualities: []string{"Bluray-1080p"}, UpgradeAllowed: true,
			Scores: map[string]int{"x265": 100},
		}},
		CustomFormats: []Named{{ID: 1, Name: "x265"}},
	}
	plan := BuildPlan([]Input{{1, radarr}}, Choices{})
	var got string
	for _, it := range plan.Group(GroupRules).Items {
		if it.Rules != nil && it.Rules.Body != nil {
			got = it.Rules.Body.ProperPolicy.Mode
		}
	}
	if got != "ignore" {
		t.Fatalf("planned proper_policy.mode = %q, want %q", got, "ignore")
	}
}

// Lidarr's "unmonitor deleted tracks" switch, when on, becomes a music item;
// off matches this server's default (look again) and is only mapped.
func TestUnmonitorDeletedTracksPlan(t *testing.T) {
	on := &Snapshot{Kind: Lidarr, Settings: map[string]any{"unkeep_deleted": true}}
	p := BuildPlan([]Input{{1, on}}, Choices{})
	var rules []Item
	for _, it := range p.Group(GroupNaming).Items {
		if it.FileRules != nil {
			rules = append(rules, it)
		}
	}
	if len(rules) != 1 || *rules[0].FileRules != (FileRulesPlan{Kind: "music", UnkeepDeleted: true}) || rules[0].Name != "Stop looking for deleted tracks" {
		t.Fatalf("items %+v", rules)
	}
	off := BuildPlan([]Input{{1, &Snapshot{Kind: Lidarr, Settings: map[string]any{"unkeep_deleted": false}}}}, Choices{})
	if !accounted(off, "lidarr settings.unkeep_deleted") {
		t.Fatal("lidarr's off switch is not accounted for")
	}
	for _, n := range off.NotMoved {
		if n.What == "unkeep_deleted" {
			t.Fatalf("listed as not moved: %+v", n)
		}
	}
}

// Turning stop looking on for tracks turns look again off for tracks only.
func TestSetUnkeepTracks(t *testing.T) {
	r := importer.DefaultFileRules()
	r.LookAgainDeletedMovies = true
	setUnkeep(&r, "music", true)
	if !unkeepOf(r, "music") || lookAgainOf(r, "music") || !r.LookAgainDeletedMovies || r.UnkeepDeletedEpisodes {
		t.Fatalf("%+v", r)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}
