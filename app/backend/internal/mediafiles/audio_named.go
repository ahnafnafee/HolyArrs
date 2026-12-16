package mediafiles

import (
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// AudioNamed is the Release's audio languages without those that are only
// words of the matched title or episode. When nothing else named one, the
// Source's list stands.
func AudioNamed(rel ReleaseFacts, set SlotSet) []string {
	p, t := rel.Parse, set.Match.Title
	if t == nil || len(p.Languages) == 0 || slices.Equal(p.Languages, p.SourceLanguages) {
		return p.Languages
	}
	titles := append([]string{t.Name}, set.EpisodeTitles...)
	if langs := releasename.WithoutTitleWords(rel.Name, releasename.Hints{Show: t.Kind == "show"}, p.Languages, titles...); len(langs) > 0 {
		return langs
	}
	return p.SourceLanguages
}
