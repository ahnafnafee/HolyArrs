package arrapi

import (
	"fmt"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// importedRules imports an old app's profile as an Import does: its own
// traits (here one scored imported format), a Never trait and a blocked
// group the owner added.
func importedRules(t *testing.T, h *hookRig, app, name string) (mediafiles.PickRules, string) {
	t.Helper()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	kind := map[string]string{"radarr": "movie", "sonarr": "show"}[app]
	body, _ := library.OldProfileRules(library.OldProfile{Qualities: []string{"WEBDL-1080p", "Bluray-1080p"},
		CutoffQualities: []string{"Bluray-1080p"}, UpgradeAllowed: true, MinScore: -50, CutoffScore: 300})
	body.Never = append(body.Never, "hardcoded_subs")
	body.BlockedGroups = []string{"BADGRP"}
	res, err := library.ImportPickRules(t.Context(), h.st, library.ImportRulesInput{App: app, ProfileKey: app + ":host:1", Name: name,
		Kinds: []string{kind}, Body: body, Traits: []library.ImportedTrait{{SourceID: app + ":host:9", Name: "Imported " + app,
			Specs: []mediafiles.OwnSpec{{Name: "grp", Kind: "name", Value: "grp"}}, Points: 100}}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return res.PickRules, res.PickRules.Body.Traits[0].Trait
}

// An imported profile is listed on its own side only, and the ready-made
// and hand-made rules keep showing on both.
func TestProfiles_ImportedListedPerSide(t *testing.T) {
	h := newHookRig(t)
	rad, _ := importedRules(t, h, "radarr", "HD-1080p")
	son, _ := importedRules(t, h, "sonarr", "Default Format")
	if byName(h.list("radarr", "qualityprofile"), rad.Name) == nil || byName(h.list("sonarr", "qualityprofile"), son.Name) == nil {
		t.Fatal("a side does not list its own imported profile")
	}
	if byName(h.list("radarr", "qualityprofile"), son.Name) != nil || byName(h.list("sonarr", "qualityprofile"), rad.Name) != nil {
		t.Fatal("a side lists the other app's imported profile")
	}
	if st, _ := h.do("radarr", "GET", fmt.Sprintf("qualityprofile/%d", son.ID), ""); st != 404 {
		t.Fatalf("radarr reads sonarr's by id: %d", st)
	}
	for _, side := range []string{"radarr", "sonarr"} {
		if byName(h.list(side, "qualityprofile"), mediafiles.GoodEverydayName) == nil {
			t.Fatalf("%s lost the ready-made rules", side)
		}
	}
}

// Recyclarr changes the scores of a profile that came from an Import: the
// call is taken, the new scores apply, and what the import and the owner
// set on the rules (the imported trait, a Never trait, blocked groups, the
// link to the import) stays.
func TestProfiles_ImportedCanBePut(t *testing.T) {
	h := newHookRig(t)
	fmts, _ := pushAll(t, h)
	rules, importedKey := importedRules(t, h, "radarr", "HD-1080p")
	names := map[int64]string{}
	for n, fid := range fmts {
		names[fid] = n
	}
	good := mediafiles.OwnTraitKey(h.formatTrait("radarr", fmts["Good group"]))
	path := fmt.Sprintf("qualityprofile/%d", rules.ID)
	st, out := h.do("radarr", "PUT", path, radarrProfile(rules.ID, rules.Name, map[int64]int{fmts["Good group"]: 10}, names))
	if st != 202 {
		t.Fatalf("put: %d %s", st, out)
	}
	got := h.rules(rules.ID)
	points := map[string]int{}
	for _, tp := range got.Body.Traits {
		points[tp.Trait] = tp.Points
	}
	if len(points) != 2 || points[good] != 10 || points[importedKey] != 100 {
		t.Fatalf("traits: %v", got.Body.Traits)
	}
	if !slices.Contains(got.Body.Never, "hardcoded_subs") || !slices.Equal(got.Body.Never, rules.Body.Never) {
		t.Fatalf("never: %v, was %v", got.Body.Never, rules.Body.Never)
	}
	if !slices.Equal(got.Body.BlockedGroups, []string{"BADGRP"}) || !slices.Equal(got.Body.MustHave, rules.Body.MustHave) {
		t.Fatalf("owner's settings lost: %+v", got.Body)
	}
	if s := got.Body.Synced; s == nil || s.From != "import" || s.ProfileID != "radarr:host:1" {
		t.Fatalf("link to the import: %+v", s)
	}
	if got.Name != rules.Name || !slices.Equal(got.Kinds, rules.Kinds) {
		t.Fatalf("name or kinds changed: %+v", got)
	}
	// What the profile carries applies: its score settings and language.
	if got.Body.MinPoints != -50 || got.Body.GoodEnoughPoints == nil || *got.Body.GoodEnoughPoints != 2000 || !slices.Equal(got.Body.Language.Wanted, []string{"fr"}) {
		t.Fatalf("sent settings: %+v", got.Body)
	}
	// The same listing now answers it as sent, and a score of 0 takes the
	// format's points off but never the imported trait's.
	if m := byName(h.list("radarr", "qualityprofile"), rules.Name); m == nil || int64(m["id"].(float64)) != rules.ID {
		t.Fatalf("listed: %v", m)
	}
	if st, out := h.do("radarr", "PUT", path, radarrProfile(rules.ID, rules.Name, map[int64]int{fmts["Good group"]: 0}, names)); st != 202 {
		t.Fatalf("second put: %d %s", st, out)
	}
	again := h.rules(rules.ID).Body
	if len(again.Traits) != 1 || again.Traits[0].Trait != importedKey || again.Traits[0].Points != 100 || !slices.Contains(again.Never, "hardcoded_subs") {
		t.Fatalf("after a zero score: %+v", again)
	}
}

// The other side cannot change an imported profile, the own side can
// remove it, and rules made in HolyArrs still answer 409.
func TestProfiles_ImportedDeleteAndSides(t *testing.T) {
	h := newHookRig(t)
	rad, _ := importedRules(t, h, "radarr", "HD-1080p")
	son, _ := importedRules(t, h, "sonarr", "Default Format")
	if st, _ := h.do("sonarr", "PUT", fmt.Sprintf("qualityprofile/%d", rad.ID), radarrProfile(rad.ID, "x", nil, nil)); st != 404 {
		t.Fatalf("sonarr puts radarr's: %d", st)
	}
	if st, _ := h.do("radarr", "DELETE", fmt.Sprintf("qualityprofile/%d", son.ID), ""); st != 404 {
		t.Fatalf("radarr deletes sonarr's: %d", st)
	}
	var preset int64
	if err := h.st.Read().QueryRow("SELECT id FROM pick_rules WHERE preset = 1 ORDER BY id LIMIT 1").Scan(&preset); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.do("radarr", "PUT", fmt.Sprintf("qualityprofile/%d", preset), radarrProfile(preset, "x", nil, nil)); st != 409 {
		t.Fatalf("put preset: %d", st)
	}
	if st, out := h.do("radarr", "DELETE", fmt.Sprintf("qualityprofile/%d", rad.ID), ""); st != 200 {
		t.Fatalf("delete own side's: %d %s", st, out)
	}
	if byName(h.list("radarr", "qualityprofile"), rad.Name) != nil {
		t.Fatal("deleted profile still listed")
	}
}
