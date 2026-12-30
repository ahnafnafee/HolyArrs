package arrapi

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Pick rules an import made from an old app's profile belong to that app's
// side: the other side does not list them, and this side may change or
// remove them, as the old app's own profile could be. An app that wants
// scores on a profile the user imported then needs no rename.

// importedApp is the old app ("sonarr" or "radarr") whose profile these
// Pick rules were imported from, or "" for rules made any other way (a copy
// the owner makes of imported rules has no profile id).
func importedApp(p mediafiles.PickRules) string {
	if s := p.Body.Synced; s != nil && s.From == "import" && s.ProfileID != "" {
		return s.App
	}
	return ""
}

// formatKeys lists, per format sent to this side, the traits that are that
// format: its own, and the ones an import made of the same format in the old
// app. Without the second kind it would score twice, once for each.
func (h *handler) formatKeys(ctx context.Context, formats []pushedFormat) (map[int64][]string, error) {
	rows, err := database.Select[mediafiles.OwnTrait](ctx, h.Store.Read(), "own_traits", "source IN ('import', ?) ORDER BY id", mediafiles.SourceArrAPI)
	if err != nil {
		return nil, err
	}
	sent := map[int64]mediafiles.OwnTrait{}
	var imported []mediafiles.OwnTrait
	for _, t := range rows {
		if t.Source == mediafiles.SourceArrAPI {
			sent[t.ID] = t
		} else if strings.HasPrefix(t.SourceID, h.side+":") {
			imported = append(imported, t)
		}
	}
	out := map[int64][]string{}
	byName := map[string]int64{}
	for _, ending := range []bool{false, true} { // a format's own name goes first
		for _, f := range formats {
			if _, ok := sent[f.TraitID]; !ok {
				continue
			}
			out[f.ID] = []string{mediafiles.OwnTraitKey(f.TraitID)}
			names := library.TraitNames(f.Name, h.side)
			if !ending {
				names = names[:1]
			}
			for _, n := range names {
				if n = strings.ToLower(n); byName[n] == 0 {
					byName[n] = f.ID
				}
			}
		}
	}
	for _, t := range imported {
		id := byName[strings.ToLower(t.Name)]
		if t.Renamed { // known by its tests instead
			id = 0
			for _, f := range formats {
				if own, ok := sent[f.TraitID]; ok && len(t.Specs) > 0 && reflect.DeepEqual(t.Specs, own.Specs) {
					id = f.ID
					break
				}
			}
		}
		if id != 0 {
			out[id] = append(out[id], mediafiles.OwnTraitKey(t.ID))
		}
	}
	return out, nil
}

// pointsOf answers what a format scores in these rules.
func pointsOf(b mediafiles.PickRulesBody, keys map[int64][]string) func(pushedFormat) int {
	points := map[string]int{}
	for _, tp := range b.Traits {
		points[tp.Trait] = tp.Points
	}
	return func(f pushedFormat) int {
		sum := 0
		for _, k := range keys[f.ID] {
			sum += points[k]
		}
		return sum
	}
}

// listedShape is a profile as this side lists it: as an app sent it, or
// written from the Pick rules when none did. Imported rules that changed
// after they were sent (imported again, or edited here) are written from the
// rules too, so an app sees what they hold now and sends its scores again.
func (h *handler) listedShape(p mediafiles.PickRules, pushed map[int64]pushedProfile, formats []pushedFormat, keys map[int64][]string) map[string]any {
	pp, ok := pushed[p.ID]
	imported := importedApp(p) != ""
	if ok && !imported {
		return profileShape(p.ID, pp, formats, nil)
	}
	if ok && database.FormatTime(p.UpdatedAt) <= pp.Updated {
		m := profileShape(p.ID, pp, formats, pointsOf(p.Body, keys))
		if h.side == "radarr" && m["language"] == nil { // sent without one, so the rules kept theirs
			m["language"] = h.rulesShape(p, formats, keys)["language"]
		}
		return m
	}
	m := h.rulesShape(p, formats, keys)
	if ok {
		m["name"] = pp.Name
	}
	return m
}

// keepImported lays a sent profile over the Pick rules an import made. Only
// what differs from the profile this side lists for them is a change: a
// profile cannot show everything the rules hold (merged quality groups, some
// languages, no good enough score), and an app sends back what it read. The
// scores of the formats it names replace the imported ones for the same
// formats. Everything else the import or the owner set stays.
func (h *handler) keepImported(ctx context.Context, old mediafiles.PickRules, row pushedProfile, sent mediafiles.PickRulesBody, in wireProfile) (mediafiles.PickRulesBody, error) {
	formats, err := listFormatRows(ctx, h.Store.Read(), h.side)
	if err != nil {
		return sent, err
	}
	keys, err := h.formatKeys(ctx, formats)
	if err != nil {
		return sent, err
	}
	pushed := map[int64]pushedProfile{}
	if row.Body != "" {
		pushed[old.ID] = row
	}
	var read wireProfile
	b, err := json.Marshal(h.listedShape(old, pushed, formats, keys))
	if err == nil {
		err = json.Unmarshal(b, &read)
	}
	if err != nil {
		return sent, err
	}
	was, _ := library.OldProfileRules(h.oldProfile(read))

	out := old.Body
	if !reflect.DeepEqual(sent.Steps, was.Steps) || !reflect.DeepEqual(sent.EqualSteps, was.EqualSteps) {
		out.Steps, out.EqualSteps = sent.Steps, sent.EqualSteps
	}
	if sent.GoodEnoughAt != was.GoodEnoughAt {
		out.GoodEnoughAt = sent.GoodEnoughAt
	}
	if !reflect.DeepEqual(sent.GoodEnoughPoints, was.GoodEnoughPoints) {
		out.GoodEnoughPoints = sent.GoodEnoughPoints
	}
	if sent.MinPoints != was.MinPoints {
		out.MinPoints = sent.MinPoints
	}
	if sent.UpgradeMinPoints != was.UpgradeMinPoints {
		out.UpgradeMinPoints = sent.UpgradeMinPoints
	}
	// Sonarr profiles carry no language, and a Radarr one may leave it out.
	if h.side == "radarr" && in.Language != nil && !reflect.DeepEqual(sent.Language, was.Language) {
		out.Language = sent.Language
	}
	// A step the profile newly allows is not also refused as a trait.
	out.Never = slices.DeleteFunc(slices.Clone(out.Never), func(t string) bool {
		allows := func(steps []mediafiles.Step) bool {
			return slices.ContainsFunc(steps, func(s mediafiles.Step) bool { return s.Allowed && s.Quality == t })
		}
		return (t == "cam" || t == "telesync") && allows(sent.Steps) && !allows(was.Steps)
	})
	scored := map[string]bool{}
	for _, s := range in.FormatItems {
		for _, k := range keys[s.Format] {
			scored[k] = true
		}
	}
	kept := make([]mediafiles.TraitPoints, 0, len(old.Body.Traits)+len(sent.Traits))
	for _, tp := range old.Body.Traits {
		if !scored[tp.Trait] {
			kept = append(kept, tp)
		}
	}
	add := slices.Clone(sent.Traits)
	if room := max(0, mediafiles.MaxTraits-len(kept)); len(add) > room {
		sort.SliceStable(add, func(i, j int) bool { return abs(add[i].Points) > abs(add[j].Points) })
		add = add[:room]
	}
	out.Traits = append(kept, add...)
	return out, nil
}
