package sources

import (
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sourceLanguagesKey keeps the Source's languages with a stored Release, so
// a held Release judged again still uses them.
const sourceLanguagesKey = "source_languages"

// addLanguages adds the languages in one Source value ("French", "fr", or a
// comma list as Newznab sends) that the reader knows.
func addLanguages(have []string, v string) []string {
	for _, part := range strings.Split(v, ",") {
		if code := mediafiles.LanguageCode(part); code != "" && !slices.Contains(have, code) {
			have = append(have, code)
		}
	}
	return have
}

// parseItem reads a result's name; languages the Source sends replace the
// ones read from the name, as Sonarr and Radarr do. lib is the shows the name
// may be of: a season named in it ("Show Rising 1-6") is read as that season.
func parseItem(it Item, h releasename.Hints, lib ...mediafiles.TitleRef) releasename.Result {
	p := mediafiles.ParseForLibrary(it.Title, h, lib)
	if len(it.Languages) > 0 {
		p.Languages = slices.Clone(it.Languages)
	}
	return p
}

// storedSourceLanguages reads back the Source's languages kept with a Release.
func storedSourceLanguages(parsed map[string]any) []string {
	raw, _ := parsed[sourceLanguagesKey].([]any)
	var out []string
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
