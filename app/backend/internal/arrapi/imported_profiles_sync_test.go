package arrapi

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func importProfile(t *testing.T, h *hookRig, old library.OldProfile, traits ...library.ImportedTrait) mediafiles.PickRules {
	t.Helper()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	body, _ := library.OldProfileRules(old)
	res, err := library.ImportPickRules(t.Context(), h.st, library.ImportRulesInput{App: "radarr", ProfileKey: "radarr:host:1", Name: "HD-1080p",
		Kinds: []string{"movie"}, Body: body, Traits: traits}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return res.PickRules
}

func hdProfile() library.OldProfile {
	return library.OldProfile{Qualities: []string{"WEBDL-1080p", "Bluray-1080p"}, CutoffQualities: []string{"Bluray-1080p"},
		UpgradeAllowed: true, CutoffScore: 300}
}

func importedFormat(n int, name string, points int) library.ImportedTrait {
	return library.ImportedTrait{SourceID: fmt.Sprintf("radarr:host:%d", n), Name: name,
		Specs: []mediafiles.OwnSpec{{Name: name, Kind: "name", Value: name}}, Points: points}
}

func (h *hookRig) sendFormat(name string) int64 {
	h.t.Helper()
	st, out := h.do("radarr", "POST", "customformat", formatBody(0, name, false, spec(name, "ReleaseTitleSpecification", false, false, "value", name)))
	return int64(decodeObj(h.t, st, out, 201)["id"].(float64))
}

// putScores sends a profile back the way Recyclarr does: as it was read,
// with only the scores of some formats changed. It answers the listed
// scores it read, by format id.
func (h *hookRig) putScores(id int64, scores map[int64]int, change func(m map[string]any)) map[int64]int {
	h.t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(h.getProfile("radarr", id)), &m); err != nil {
		h.t.Fatal(err)
	}
	listed := map[int64]int{}
	for _, it := range m["formatItems"].([]any) {
		f := it.(map[string]any)
		fid := int64(f["format"].(float64))
		listed[fid] = int(f["score"].(float64))
		if s, ok := scores[fid]; ok {
			f["score"] = s
		}
	}
	if change != nil {
		change(m)
	}
	b, _ := json.Marshal(m)
	if st, out := h.do("radarr", "PUT", fmt.Sprintf("qualityprofile/%d", id), string(b)); st != 202 {
		h.t.Fatalf("put: %d %s", st, out)
	}
	return listed
}

// totals adds up a rule's points per format name, whichever trait holds them.
func (h *hookRig) totals(id int64, names map[string][]string) map[string]int {
	h.t.Helper()
	out := map[string]int{}
	for _, tp := range h.rules(id).Body.Traits {
		for name, keys := range names {
			if slices.Contains(keys, tp.Trait) {
				out[name] += tp.Points
			}
		}
	}
	return out
}

// A format the import brought and the app then sends too is one format: it
// lists with its real score, scores once, and follows the app's changes.
// Imported formats the app never sent keep their points.
func TestProfiles_ImportedFormatSentAgainScoresOnce(t *testing.T) {
	for _, sentFirst := range []bool{false, true} {
		h := newHookRig(t)
		var x int64
		if sentFirst { // the import's trait then takes "x265 (movies)"
			x = h.sendFormat("x265")
		}
		rules := importProfile(t, h, hdProfile(), importedFormat(9, "x265", 100), importedFormat(10, "only here", 70))
		if !sentFirst {
			x = h.sendFormat("X265")
		}
		names := map[string][]string{"x265": {rules.Body.Traits[0].Trait, mediafiles.OwnTraitKey(h.formatTrait("radarr", x))}, "only here": {rules.Body.Traits[1].Trait}}
		check := func(when string, want map[string]int) {
			t.Helper()
			if got := h.totals(rules.ID, names); !reflect.DeepEqual(got, want) {
				t.Fatalf("sent first %v, %s: points %v, want %v", sentFirst, when, got, want)
			}
		}
		if l := h.putScores(rules.ID, nil, nil); l[x] != 100 {
			t.Fatalf("listed %v, want 100", l)
		}
		check("sent back", map[string]int{"x265": 100, "only here": 70})
		h.putScores(rules.ID, map[int64]int{x: 50}, nil)
		check("changed to 50", map[string]int{"x265": 50, "only here": 70})
		h.putScores(rules.ID, map[int64]int{x: 0}, nil)
		check("reset to 0", map[string]int{"only here": 70})
		// A format sent only after the profile lists its imported score too.
		y := h.sendFormat("only here")
		names["only here"] = append(names["only here"], mediafiles.OwnTraitKey(h.formatTrait("radarr", y)))
		if l := h.putScores(rules.ID, map[int64]int{x: 20}, nil); l[y] != 70 {
			t.Fatalf("a later format listed %v, want 70", l)
		}
		check("later format", map[string]int{"x265": 20, "only here": 70})
	}
}

// An imported trait the owner renamed is still the same format.
func TestProfiles_ImportedRenamedTraitScoresOnce(t *testing.T) {
	h := newHookRig(t)
	rules := importProfile(t, h, hdProfile(), importedFormat(9, "x265", 100), importedFormat(10, "other", 70))
	h.exec("UPDATE own_traits SET name = 'Mine', renamed = 1 WHERE source_id = 'radarr:host:9'")
	x := h.sendFormat("x265")
	if l := h.putScores(rules.ID, map[int64]int{x: 40}, nil); l[x] != 100 {
		t.Fatalf("listed %v, want 100", l)
	}
	got := h.rules(rules.ID).Body.Traits
	if len(got) != 2 || got[0].Points != 70 || got[1].Points != 40 {
		t.Fatalf("traits %v", got)
	}
}

// A profile whose scores already match is not sent again, so a format's new
// pattern has to reach the import's trait too. The longest names count: their
// ending is cut.
func TestProfiles_ImportedFollowsANewPattern(t *testing.T) {
	h := newHookRig(t)
	long := "a long format name that is cut when its ending is added!!"
	h.exec("INSERT INTO own_traits (name, match, terms, created_at, created_by, updated_at, updated_by) SELECT ?, 'name', '[]', created_at, created_by, updated_at, updated_by FROM pick_rules LIMIT 1", long)
	rules := importProfile(t, h, hdProfile(), importedFormat(9, long, 100))
	x := h.sendFormat(long)
	st, out := h.do("radarr", "PUT", fmt.Sprintf("customformat/%d", x), formatBody(x, long, false, spec(long, "ReleaseTitleSpecification", false, false, "value", "newer")))
	if st != 202 {
		t.Fatalf("format: %d %s", st, out)
	}
	var id int64
	if _, err := fmt.Sscanf(rules.Body.Traits[0].Trait, "own:%d", &id); err != nil {
		t.Fatal(err)
	}
	if tr := h.trait(id); tr.Name == long || len(tr.Specs) != 1 || tr.Specs[0].Value != "newer" {
		t.Fatalf("the import's trait: %+v", tr)
	}
	if l := h.putScores(rules.ID, nil, nil); l[x] != 100 || len(h.rules(rules.ID).Body.Traits) != 1 {
		t.Fatalf("listed %v, traits %v", l, h.rules(rules.ID).Body.Traits)
	}
}

// An app that once left the language out still reads and changes it, and
// never undoes a cam quality the owner refuses.
func TestProfiles_ImportedLanguageLeftOutOnce(t *testing.T) {
	h := newHookRig(t)
	old := hdProfile()
	old.Qualities, old.Language, old.LanguageCode = append(old.Qualities, "CAM"), "English", "en"
	rules := importProfile(t, h, old)
	rules.Body.Never = append(rules.Body.Never, "cam")
	if _, err := library.UpdatePickRules(t.Context(), h.st, rules.ID, library.PickRulesInput{Name: rules.Name, Kinds: rules.Kinds, Body: rules.Body}, domain.System); err != nil {
		t.Fatal(err)
	}
	h.putScores(rules.ID, nil, func(m map[string]any) { delete(m, "language") })
	h.putScores(rules.ID, nil, func(m map[string]any) {
		if l, _ := m["language"].(map[string]any); l["name"] != "English" {
			t.Fatalf("listed language %v", m["language"])
		}
		m["language"] = map[string]any{"id": -1, "name": "Any"}
	})
	got := h.rules(rules.ID).Body
	if len(got.Language.Wanted) < 5 || !slices.Contains(got.Never, "cam") {
		t.Fatalf("language %+v, never %v", got.Language, got.Never)
	}
}

// Changing only scores leaves every setting the profile's list cannot show:
// merged quality groups, Latin American Spanish, an empty good enough score.
func TestProfiles_ImportedScoresOnlyKeepsTheRest(t *testing.T) {
	h := newHookRig(t)
	old := hdProfile()
	old.Groups = [][]string{{"WEBDL-1080p", "Bluray-1080p"}}
	old.Language, old.LanguageCode = "Spanish (Latino)", "es"
	rules := importProfile(t, h, old, importedFormat(9, "x265", 100))
	body := rules.Body
	body.GoodEnoughPoints = nil
	if len(body.EqualSteps) != 1 || len(body.Language.SpanishVersions) != 1 {
		t.Fatalf("import: %+v", body)
	}
	if _, err := library.UpdatePickRules(t.Context(), h.st, rules.ID, library.PickRulesInput{Name: rules.Name, Kinds: rules.Kinds, Body: body}, domain.System); err != nil {
		t.Fatal(err)
	}
	x := h.sendFormat("x265")
	for _, score := range []int{100, 40, 60} { // the first call, then ones read from the stored profile
		h.putScores(rules.ID, map[int64]int{x: score}, nil)
		got := h.rules(rules.ID).Body
		if !reflect.DeepEqual(got.EqualSteps, body.EqualSteps) || !reflect.DeepEqual(got.Language, body.Language) || got.GoodEnoughPoints != nil {
			t.Fatalf("score %d: groups %v, language %+v, good enough %v", score, got.EqualSteps, got.Language, got.GoodEnoughPoints)
		}
		if len(got.Traits) != 1 || got.Traits[0].Points != score {
			t.Fatalf("score %d: %v", score, got.Traits)
		}
	}
	// What the app really changes still applies.
	h.putScores(rules.ID, nil, func(m map[string]any) {
		m["language"] = map[string]any{"id": 1, "name": "English"}
		m["cutoffFormatScore"] = 500
	})
	got := h.rules(rules.ID).Body
	if !slices.Equal(got.Language.Wanted, []string{"en"}) || got.GoodEnoughPoints == nil || *got.GoodEnoughPoints != 500 || len(got.EqualSteps) != 1 {
		t.Fatalf("changed: %+v", got)
	}
}

// After a second import, or an edit in HolyArrs, the list answers the rules
// as they are now, so a sync sends its scores again and undoes no edit.
func TestProfiles_ImportedListsLaterChanges(t *testing.T) {
	h := newHookRig(t)
	rules := importProfile(t, h, hdProfile())
	x := h.sendFormat("x265")
	h.putScores(rules.ID, map[int64]int{x: 50}, nil)
	time.Sleep(20 * time.Millisecond)
	importProfile(t, h, hdProfile())
	if l := h.putScores(rules.ID, map[int64]int{x: 50}, nil); l[x] != 0 {
		t.Fatalf("after importing again it lists %v, but the rules have no such points", l)
	}
	time.Sleep(20 * time.Millisecond)
	now := h.rules(rules.ID)
	for i := range now.Body.Steps {
		if now.Body.Steps[i].Quality == "720p_web" {
			now.Body.Steps[i].Allowed = true
		}
	}
	if _, err := library.UpdatePickRules(t.Context(), h.st, now.ID, library.PickRulesInput{Name: now.Name, Kinds: now.Kinds, Body: now.Body}, domain.System); err != nil {
		t.Fatal(err)
	}
	h.putScores(rules.ID, map[int64]int{x: 60}, nil)
	got := h.rules(rules.ID).Body
	if !slices.ContainsFunc(got.Steps, func(s mediafiles.Step) bool { return s.Quality == "720p_web" && s.Allowed }) || got.Traits[0].Points != 60 {
		t.Fatalf("the owner's edit was undone: %+v %v", got.Steps, got.Traits)
	}
}

// Settings that say nothing about waits or repacks leave an imported
// profile's own, and a changed size row brings its preferred size.
func TestProfiles_ImportedKeepsSettingsAgainstOtherChanges(t *testing.T) {
	h := newHookRig(t)
	rules := importedWithSizes(t, h)
	h.putScores(rules.ID, nil, nil)
	_, media := h.do("radarr", "GET", "config/mediamanagement", "")
	var m map[string]any
	_ = json.Unmarshal([]byte(media), &m)
	m["enableMediaInfo"] = false
	b, _ := json.Marshal(m)
	if st, out := h.do("radarr", "PUT", "config/mediamanagement", string(b)); st != 202 {
		t.Fatalf("media: %d %s", st, out)
	}
	d := h.list("radarr", "delayprofile")[0]
	d["usenetDelay"] = 45
	b, _ = json.Marshal(d)
	if st, out := h.do("radarr", "PUT", "delayprofile/1", string(b)); st != 202 {
		t.Fatalf("delay: %d %s", st, out)
	}
	rules.Body.Protocol.WaitMinutesUsenet = 45 // the one thing that changed
	if st, out := h.do("radarr", "POST", "delayprofile", `{"enableUsenet":true,"enableTorrent":true,"preferredProtocol":"torrent","usenetDelay":5,"torrentDelay":5,"tags":[1]}`); st != 201 {
		t.Fatalf("delay: %d %s", st, out)
	}
	got := h.rules(rules.ID).Body
	if got.ProperPolicy != rules.Body.ProperPolicy || got.Protocol != rules.Body.Protocol {
		t.Fatalf("repack rule %+v, waits %+v", got.ProperPolicy, got.Protocol)
	}
	rows := h.list("radarr", "qualitydefinition")
	for _, n := range []string{"WEBDL-1080p", "WEBRip-1080p"} {
		r := byName2(rows, n)
		r["minSize"], r["maxSize"], r["preferredSize"] = 5, 90, 60
	}
	b, _ = json.Marshal(rows)
	if st, out := h.do("radarr", "PUT", "qualitydefinition/update", string(b)); st != 202 {
		t.Fatalf("sizes: %d %s", st, out)
	}
	if l := h.rules(rules.ID).Body.SizeLimits["1080p_web"]; l.Preferred != 60*mib || l.Max != 90*mib {
		t.Fatalf("1080p_web: %+v", l)
	}
	// A setting that really changes still applies.
	m["downloadPropersAndRepacks"] = "doNotPrefer"
	b, _ = json.Marshal(m)
	if st, _ := h.do("radarr", "PUT", "config/mediamanagement", string(b)); st != 202 || h.rules(rules.ID).Body.ProperPolicy.Mode != "ignore" {
		t.Fatalf("a changed repack choice: %d %+v", st, h.rules(rules.ID).Body.ProperPolicy)
	}
}

// Rules an app sent take the side's settings on every call, as before.
func TestProfiles_PushedTakeADefaultDelay(t *testing.T) {
	h := newHookRig(t)
	_, id := pushAll(t, h)
	b, _ := json.Marshal(h.list("radarr", "delayprofile")[0])
	if st, out := h.do("radarr", "PUT", "delayprofile/1", string(b)); st != 202 {
		t.Fatalf("delay: %d %s", st, out)
	}
	if p := h.rules(id).Body.Protocol.Prefer; p != "usenet" {
		t.Fatalf("prefer %q, want usenet", p)
	}
}

// Imported rules the owner also uses for the other kind stay on that side's
// list, where they can be picked but not changed.
func TestProfiles_ImportedForBothKindsListsOnBoth(t *testing.T) {
	h := newHookRig(t)
	rules := importProfile(t, h, hdProfile())
	if _, err := library.UpdatePickRules(t.Context(), h.st, rules.ID, library.PickRulesInput{Name: rules.Name, Kinds: []string{"movie", "show"}, Body: rules.Body}, domain.System); err != nil {
		t.Fatal(err)
	}
	if byName(h.list("sonarr", "qualityprofile"), rules.Name) == nil {
		t.Fatal("sonarr lost rules that shows use")
	}
	if st, _ := h.do("sonarr", "DELETE", fmt.Sprintf("qualityprofile/%d", rules.ID), ""); st != 409 {
		t.Fatalf("sonarr deletes radarr's: %d", st)
	}
}
