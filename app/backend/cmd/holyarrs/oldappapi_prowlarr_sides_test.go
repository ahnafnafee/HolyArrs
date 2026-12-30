package main

import (
	"database/sql"
	"slices"
	"strings"
	"testing"
)

// One Prowlarr site pushed by both apps is one Source (#1748). Each app
// reads back what it sent, so neither rewrites the other's values forever,
// and a change, a remove and a pair folded on upgrade (its second app
// keeps its old id) all work per app.
func TestOldAppProwlarrSides(t *testing.T) {
	t.Parallel()
	for _, folded := range []bool{false, true} {
		f := newOldAppFix(t)
		f.turnOn()
		feed := newProwlarrFeed(t)
		type app struct {
			side, key string
			sent      map[string]any
			id        int64
		}
		newApp := func(side, key string, set map[string]any) *app {
			list := arrList(t, "schema", f.arrOK(key, "GET", "/"+side+"/api/v3/indexer/schema", "", 200), 2)
			return &app{side: side, key: key, sent: fillIndexer(t, list[1], "Lab (Prowlarr)", feed.URL+"/1/", set)}
		}
		son := newApp("sonarr", f.sonarrKey, map[string]any{"categories": []any{5030}, "minimumSeeders": 2,
			"seedCriteria.seedTime": 60, "seedCriteria.seasonPackSeedTime": 240})
		rad := newApp("radarr", f.radarrKey, map[string]any{"categories": []any{2040}, "minimumSeeders": 3, "seedCriteria.seedTime": 90})
		rad.sent["priority"] = 30
		path := func(a *app) string { return "/" + a.side + "/api/v3/indexer" }
		add := func(a *app) {
			a.id = num(f.arrOK(a.key, "POST", path(a), jsonOf(a.sent), 201).(map[string]any)["id"])
		}
		add(son)
		// A pack ratio set in HolyArrs, which Prowlarr never sends.
		if err := f.s.Write(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE sources SET limits = json_set(limits, '$.seed_goal.pack_ratio', 3) WHERE id = ?`, son.id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		add(rad)
		source := son.id
		if folded {
			// As the upgrade leaves a folded pair: the movies app still
			// knows the id of the copy that is gone.
			rad.id = source + 100
			if err := f.s.Write(t.Context(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE sources SET extra = json_set(extra, '$.old_app_id_radarr', ?) WHERE id = ?`, arrItoa(rad.id), source)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		src := f.mustSource(source)
		if g := src.Limits.SeedGoal; g == nil || g.PackMinutes == nil || *g.PackMinutes != 240 {
			t.Errorf("the movies push dropped the season pack time: %+v", g)
		}
		packRatio := func(when string) {
			t.Helper()
			if g := f.mustSource(source).Limits.SeedGoal; g == nil || g.PackRatio == nil || *g.PackRatio != 3 {
				t.Errorf("%s dropped the pack ratio: %+v", when, g)
			}
		}
		packRatio("the movies push")
		if !slices.Equal(src.Categories["tv"], []int{5030}) || !slices.Equal(src.Categories["movie"], []int{2040}) {
			t.Errorf("categories: %v", src.Categories)
		}
		reads := func(when string, a *app) {
			t.Helper()
			one := f.arrOK(a.key, "GET", path(a)+"/"+arrItoa(a.id), "", 200).(map[string]any)
			listed := arrList(t, "indexers", f.arrOK(a.key, "GET", path(a), "", 200), 1)[0].(map[string]any)
			want := fillIndexer(t, a.sent, a.sent["name"].(string), "", nil)
			for _, k := range []string{"baseUrl", "apiPath"} {
				setField(want, k, fieldOf(a.sent, k))
			}
			setField(want, "apiKey", "********")
			for _, got := range []map[string]any{one, listed} {
				if num(got["id"]) != a.id || prowlarrManaged(got) != prowlarrManaged(want) {
					t.Fatalf("folded=%v %s: %s reads id %v\n%s\nwant id %d\n%s", folded, when, a.side, got["id"], prowlarrManaged(got), a.id, prowlarrManaged(want))
				}
			}
		}
		put := func(a *app) {
			a.sent["id"] = a.id
			f.arrOK(a.key, "PUT", path(a)+"/"+arrItoa(a.id), jsonOf(a.sent), 202)
		}
		reads("after adding", son)
		reads("after adding", rad)
		// Unchanged updates write nothing, though the two apps differ.
		before := f.mustSource(source)
		put(son)
		put(rad)
		if after := f.mustSource(source); !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("folded=%v: an unchanged update wrote the Source", folded)
		}
		// A change in one app is written; the other still reads its own.
		rad.sent["priority"] = 12
		put(rad)
		if src = f.mustSource(source); src.Priority != 12 || !slices.Equal(src.Kinds, []string{"movie", "tv"}) {
			t.Fatalf("folded=%v changed: %+v", folded, src)
		}
		reads("after a movies change", rad)
		// A rename reaches the Source from whichever app writes first.
		son.sent["name"] = "Lab 2 (Prowlarr)"
		put(son)
		packRatio("the shows push")
		reads("after a rename", son)
		reads("after a rename", rad)
		rad.sent["name"] = "Lab 2 (Prowlarr)"
		put(rad)
		reads("after both renamed", rad)
		if n := f.mustSource(source).Name; n != "Lab 2 (Prowlarr)" {
			t.Errorf("name %q", n)
		}
		// Each app removes only its own side; the last one removes the Source.
		first, second := son, rad
		if folded {
			first, second = rad, son
		}
		f.arrOK(first.key, "DELETE", path(first)+"/"+arrItoa(first.id), "", 200)
		src = f.mustSource(source)
		want := map[string]string{"sonarr": "movie", "radarr": "tv"}[first.side]
		if !slices.Equal(src.Kinds, []string{want}) || len(src.Categories) != 1 {
			t.Fatalf("folded=%v after %s left: %v %v", folded, first.side, src.Kinds, src.Categories)
		}
		arrList(t, "left", f.arrOK(first.key, "GET", path(first), "", 200), 0)
		put(second)
		reads("alone", second)
		f.arrOK(second.key, "DELETE", path(second)+"/"+arrItoa(second.id), "", 200)
		if _, err := f.source(source); err == nil {
			t.Fatalf("folded=%v: the Source is still there", folded)
		}
	}
}

func fieldOf(m map[string]any, name string) any {
	for _, x := range m["fields"].([]any) {
		if f := x.(map[string]any); f["name"] == name {
			return f["value"]
		}
	}
	return nil
}

func setField(m map[string]any, name string, v any) {
	for _, x := range m["fields"].([]any) {
		if f := x.(map[string]any); f["name"] == name {
			f["value"] = v
		}
	}
}

// Another Prowlarr (another key) at the same indexer path is another site.
func TestOldAppProwlarrOtherKeyStaysApart(t *testing.T) {
	t.Parallel()
	f := newOldAppFix(t)
	f.turnOn()
	feed := newProwlarrFeed(t)
	tmpl := func(key, side string) any {
		return arrList(t, "schema", f.arrOK(key, "GET", "/"+side+"/api/v3/indexer/schema", "", 200), 2)[1]
	}
	son := fillIndexer(t, tmpl(f.sonarrKey, "sonarr"), "Lab (Prowlarr)", feed.URL+"/1/", nil)
	rad := fillIndexer(t, tmpl(f.radarrKey, "radarr"), "Lab (Prowlarr)", strings.Replace(feed.URL, "127.0.0.1", "localhost", 1)+"/1/", map[string]any{"apiKey": strings.Repeat("z", 32)})
	a := num(f.arrOK(f.sonarrKey, "POST", "/sonarr/api/v3/indexer", jsonOf(son), 201).(map[string]any)["id"])
	b := num(f.arrOK(f.radarrKey, "POST", "/radarr/api/v3/indexer?forceSave=true", jsonOf(rad), 201).(map[string]any)["id"])
	if a == b {
		t.Fatalf("a site with another key joined Source %d", a)
	}
}
