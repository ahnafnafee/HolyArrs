package arrapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Recyclarr reads the profile template and the language list before it
// syncs, and builds the profiles it creates on the template. The template
// lists every quality of the side once, none allowed, and a zero score for
// every format; a profile built on it can be sent back.
func TestProfiles_SchemaForRecyclarr(t *testing.T) {
	h := newHookRig(t)
	fmts, _ := pushAll(t, h)
	for _, side := range []string{"radarr", "sonarr"} {
		st, out := h.do(side, "GET", "qualityprofile/schema", "")
		m := decodeObj(t, st, out, 200)
		items, _ := m["items"].([]any)
		if len(items) != len(sideQualities[side]) {
			t.Fatalf("%s: %d items, want %d", side, len(items), len(sideQualities[side]))
		}
		seen := map[float64]bool{}
		for _, it := range items {
			e := it.(map[string]any)
			q := e["quality"].(map[string]any)
			if e["allowed"] != false || seen[q["id"].(float64)] {
				t.Fatalf("%s: item %v", side, e)
			}
			seen[q["id"].(float64)] = true
		}
		// Worst first, as the old apps list them: 2160p Remux is the last step.
		last := items[len(items)-1].(map[string]any)["quality"].(map[string]any)["name"]
		if want := map[string]string{"radarr": "Remux-2160p", "sonarr": "Bluray-2160p Remux"}[side]; last != want {
			t.Fatalf("%s: last item %v, want %s", side, last, want)
		}
		_, hasLang := m["language"]
		if hasLang != (side == "radarr") {
			t.Fatalf("%s: language %v", side, m["language"])
		}
		fi, _ := m["formatItems"].([]any)
		want := 0
		if side == "radarr" {
			want = len(fmts)
		}
		if len(fi) != want {
			t.Fatalf("%s: %d format items, want %d", side, len(fi), want)
		}
		for _, f := range fi {
			if f.(map[string]any)["score"].(float64) != 0 {
				t.Fatalf("%s: score in template: %v", side, f)
			}
		}
	}

	// A profile made from the template, as Recyclarr sends it.
	st, out := h.do("radarr", "GET", "qualityprofile/schema", "")
	m := decodeObj(t, st, out, 200)
	for _, it := range m["items"].([]any) {
		e := it.(map[string]any)
		if e["quality"].(map[string]any)["name"] == "WEBDL-1080p" {
			e["allowed"] = true
		}
	}
	for _, f := range m["formatItems"].([]any) {
		if f.(map[string]any)["name"] == "Banned" {
			f.(map[string]any)["score"] = -10000
		}
	}
	m["name"], m["cutoff"], m["upgradeAllowed"] = "From template", 3, true
	b, _ := json.Marshal(m)
	st, out = h.do("radarr", "POST", "qualityprofile", string(b))
	id := int64(decodeObj(t, st, out, 201)["id"].(float64))
	p := h.rules(id)
	if len(p.Body.Traits) != 1 || p.Body.Traits[0].Points != -10000 || p.Body.GoodEnoughAt != "1080p_web" {
		t.Fatalf("rules from template: %+v", p.Body)
	}
	// Any, as the template asks, takes every language.
	if !p.Body.Language.OriginalOK || !slices.Equal(p.Body.Language.Wanted, mediafiles.PickLanguages()) {
		t.Fatalf("template language should take every language: %+v", p.Body.Language)
	}
}

// The language list names every language of the side by its id; only the
// Radarr side has Any.
func TestLanguages_List(t *testing.T) {
	h := newHookRig(t)
	for _, side := range []string{"radarr", "sonarr"} {
		l := h.list(side, "language")
		if len(l) != len(sideLanguages[side]) {
			t.Fatalf("%s: %d languages, want %d", side, len(l), len(sideLanguages[side]))
		}
		en := byName(l, "English")
		if en == nil || en["id"].(float64) != 1 || en["nameLower"] != "english" {
			t.Fatalf("%s: English %v", side, en)
		}
		if (byName(l, "Any") != nil) != (side == "radarr") {
			t.Fatalf("%s: Any listed wrong", side)
		}
		for i := 1; i < len(l); i++ {
			if l[i-1]["id"].(float64) >= l[i]["id"].(float64) {
				t.Fatalf("%s: not in id order at %d", side, i)
			}
		}
	}
}

// One language by its id answers in the list's form, on both sides. Any has
// an id below zero and only the Radarr side has it; an id no language has
// is a 404.
func TestLanguages_One(t *testing.T) {
	h := newHookRig(t)
	for _, side := range []string{"radarr", "sonarr"} {
		st, out := h.do(side, "GET", "language/1", "")
		if en := decodeObj(t, st, out, 200); en["id"].(float64) != 1 || en["name"] != "English" || en["nameLower"] != "english" {
			t.Fatalf("%s: English %v", side, en)
		}
		for _, id := range []string{"9999", "x"} {
			if st, out := h.do(side, "GET", "language/"+id, ""); st != 404 {
				t.Fatalf("%s: language %s: %d %s", side, id, st, out)
			}
		}
	}
	any := byName(h.list("radarr", "language"), "Any")
	st, out := h.do("radarr", "GET", fmt.Sprintf("language/%v", any["id"]), "")
	if got := decodeObj(t, st, out, 200); got["name"] != "Any" {
		t.Fatalf("radarr Any: %v", got)
	}
	if st, out := h.do("sonarr", "GET", fmt.Sprintf("language/%v", any["id"]), ""); st != 404 {
		t.Fatalf("sonarr Any: %d %s", st, out)
	}
}
