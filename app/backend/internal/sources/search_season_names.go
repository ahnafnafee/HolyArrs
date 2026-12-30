package sources

import (
	"slices"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// nameSeasons gives the set the names Releases may use for its seasons.
func (set *showSet) nameSeasons(parts []mediafiles.Part) {
	ref := set.ref()
	ref.NameSeasons(parts)
	set.seasonNames, set.seasonWords = ref.SeasonNames, ref.SeasonWords
}

// seasonNameQueries are the extra searches for a season that has names of
// its own: the show's name and the season's ("Some Show Rising"), as releases
// of such seasons are named instead of "S02". None for a season with only a
// number.
func seasonNameQueries(set showSet, season int) []Query {
	var out []Query
	base := shortShowName(set.ti)
	names := []string{set.seasonNames[season]}
	for _, w := range set.seasonWords[season] {
		names = append(names, w.Name)
	}
	for _, name := range names {
		if name == "" || slices.ContainsFunc(out, func(q Query) bool { return strings.EqualFold(q.Title, base+" "+name) }) {
			continue
		}
		out = append(out, Query{TV: true, Title: base + " " + name})
	}
	return out
}

// shortShowName is the show's name without its subtitle when one of its
// other names is just that: "Tales of Symphonia" for "Tales of Symphonia: The
// Animation". Releases leave it out, and those that don't are found as well.
func shortShowName(ti mediafiles.Title) string {
	name := ti.SearchName()
	whole, best := releasename.WholeName(name)+" ", name
	for _, a := range ti.SearchAliases() {
		letters := 0
		for _, r := range a {
			if unicode.IsLetter(r) {
				letters++
			}
		}
		if letters >= 4 && len(a) < len(best) && strings.HasPrefix(whole, releasename.WholeName(a)+" ") {
			best = a
		}
	}
	return best
}
