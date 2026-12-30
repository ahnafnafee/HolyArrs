package arrapi

import (
	"encoding/json"
	"fmt"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// importedWithSizes imports a Radarr profile the way an Import does when it
// read the old app's size table: per-minute limits on the ladder steps, and
// the owner's own settings next to them.
func importedWithSizes(t *testing.T, h *hookRig) mediafiles.PickRules {
	t.Helper()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	body, _ := library.OldProfileRules(library.OldProfile{Qualities: []string{"WEBDL-1080p", "Bluray-1080p"},
		CutoffQualities: []string{"Bluray-1080p"}, UpgradeAllowed: true, MinScore: -50, CutoffScore: 300,
		Sizes: []library.OldQualitySize{
			{Quality: "WEBDL-1080p", Min: 5, Max: 90, Preferred: 40},
			{Quality: "Bluray-1080p", Min: 10, Max: 0},
		}})
	if len(body.SizeLimits) == 0 {
		t.Fatal("the import brought no size limits")
	}
	body.Never = append(body.Never, "hardcoded_subs")
	body.BlockedGroups = []string{"BADGRP"}
	body.MustHave = []string{"hdr10"}
	body.Keep = []string{"atmos"}
	body.Tags = []string{"anime"}
	body.ReplaceUnderMin = true
	body.Protocol = mediafiles.ProtocolRule{Prefer: "torrent", WaitMinutesTorrent: 30, WaitMinutesUsenet: 15, SkipWaitAtGoodEnough: true}
	body.ProperPolicy = mediafiles.ProperPolicy{Mode: "prefer_only"}
	res, err := library.ImportPickRules(t.Context(), h.st, library.ImportRulesInput{App: "radarr", ProfileKey: "radarr:host:1", Name: "HD-1080p",
		Kinds: []string{"movie"}, Body: body, Traits: []library.ImportedTrait{{SourceID: "radarr:host:9", Name: "Imported radarr",
			Specs: []mediafiles.OwnSpec{{Name: "grp", Kind: "name", Value: "grp"}}, Points: 100}}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return res.PickRules
}

// storedRules is a Pick rules row as stored, without its timestamps.
func (h *hookRig) storedRules(id int64) string {
	h.t.Helper()
	p := h.rules(id)
	b, err := json.Marshal(map[string]any{"name": p.Name, "kinds": p.Kinds, "body": p.Body})
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

// getProfile is the profile as the list answers it, the body Recyclarr sends
// back when it has nothing to change.
func (h *hookRig) getProfile(side string, id int64) string {
	h.t.Helper()
	st, out := h.do(side, "GET", fmt.Sprintf("qualityprofile/%d", id), "")
	if st != 200 {
		h.t.Fatalf("get profile: %d %s", st, out)
	}
	return out
}

// Sending an imported profile back as it was read changes nothing on its
// Pick rules: the old app's profile has no sizes, so the limits the import
// brought stay as they were, with everything else.
func TestProfiles_ImportedPutOfTheGetBodyChangesNothing(t *testing.T) {
	h := newHookRig(t)
	rules := importedWithSizes(t, h)
	before := h.storedRules(rules.ID)
	path := fmt.Sprintf("qualityprofile/%d", rules.ID)
	for i := range 2 {
		if st, out := h.do("radarr", "PUT", path, h.getProfile("radarr", rules.ID)); st != 202 {
			t.Fatalf("put %d: %d %s", i, st, out)
		}
		if after := h.storedRules(rules.ID); after != before {
			t.Fatalf("put %d changed the rules:\nbefore %s\nafter  %s", i, before, after)
		}
	}
}

// The size table of an app that never set sizes (every row 0 and open, as
// the list shows it) is not a size limit: sending it back, then the profile,
// leaves the imported limits alone.
func TestProfiles_ImportedKeepsSizesAgainstAnUntouchedTable(t *testing.T) {
	h := newHookRig(t)
	rules := importedWithSizes(t, h)
	before := h.storedRules(rules.ID)
	rows, err := json.Marshal(h.list("radarr", "qualitydefinition"))
	if err != nil {
		t.Fatal(err)
	}
	if st, out := h.do("radarr", "PUT", "qualitydefinition/update", string(rows)); st != 202 {
		t.Fatalf("put sizes: %d %s", st, out)
	}
	if st, out := h.do("radarr", "PUT", fmt.Sprintf("qualityprofile/%d", rules.ID), h.getProfile("radarr", rules.ID)); st != 202 {
		t.Fatalf("put profile: %d %s", st, out)
	}
	if after := h.storedRules(rules.ID); after != before {
		t.Fatalf("the rules changed:\nbefore %s\nafter  %s", before, after)
	}
}

// Every settings call of the old apps sent back as it was read, before and
// after the profile, changes nothing on the imported rules.
func TestProfiles_ImportedKeepsSettingsAgainstUnchangedCalls(t *testing.T) {
	h := newHookRig(t)
	rules := importedWithSizes(t, h)
	before := h.storedRules(rules.ID)
	sendBack := func(when string) {
		t.Helper()
		for _, c := range []struct{ method, path, list string }{
			{"PUT", "qualitydefinition/update", "qualitydefinition"},
			{"PUT", "delayprofile/1", "delayprofile"},
			{"PUT", "config/mediamanagement", "config/mediamanagement"},
		} {
			var body string
			if c.list == "config/mediamanagement" {
				_, body = h.do("radarr", "GET", c.list, "")
			} else {
				rows, err := json.Marshal(h.list("radarr", c.list))
				if err != nil {
					t.Fatal(err)
				}
				body = string(rows)
				if c.list == "delayprofile" {
					body = body[1 : len(body)-1] // the one default rule
				}
			}
			if st, out := h.do("radarr", c.method, c.path, body); st != 202 {
				t.Fatalf("%s %s: %d %s", when, c.path, st, out)
			}
			if after := h.storedRules(rules.ID); after != before {
				t.Fatalf("%s %s changed the rules:\nbefore %s\nafter  %s", when, c.path, before, after)
			}
		}
	}
	sendBack("before the profile")
	if st, out := h.do("radarr", "PUT", fmt.Sprintf("qualityprofile/%d", rules.ID), h.getProfile("radarr", rules.ID)); st != 202 {
		t.Fatalf("put profile: %d %s", st, out)
	}
	sendBack("after the profile")
}

// A size table that really changes one quality changes that step of an
// imported profile and no other.
func TestProfiles_ImportedTakesOnlyTheChangedSizeRow(t *testing.T) {
	h := newHookRig(t)
	rules := importedWithSizes(t, h)
	if st, out := h.do("radarr", "PUT", fmt.Sprintf("qualityprofile/%d", rules.ID), h.getProfile("radarr", rules.ID)); st != 202 {
		t.Fatalf("put profile: %d %s", st, out)
	}
	row := byName2(h.list("radarr", "qualitydefinition"), "Remux-2160p")
	row["minSize"], row["maxSize"] = 2, 50
	b, _ := json.Marshal(row)
	if st, out := h.do("radarr", "PUT", fmt.Sprintf("qualitydefinition/%v", row["id"]), string(b)); st != 202 {
		t.Fatalf("put size: %d %s", st, out)
	}
	got := h.rules(rules.ID).Body.SizeLimits
	want := rules.Body.SizeLimits
	if len(got) != len(want)+1 {
		t.Fatalf("limits %+v, want the import's %+v and 2160p_remux", got, want)
	}
	for step, l := range want {
		if got[step] != l {
			t.Fatalf("step %s: %+v, was %+v", step, got[step], l)
		}
	}
	if l := got["2160p_remux"]; l.Min != 2*1<<20 || l.Max != 50*1<<20 || !l.PerMinute {
		t.Fatalf("2160p_remux: %+v", l)
	}
}

func byName2(l []map[string]any, title string) map[string]any {
	for _, m := range l {
		if m["title"] == title {
			return m
		}
	}
	return nil
}
