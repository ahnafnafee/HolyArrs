package mediafiles

import (
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// DubbedAway reports a name that says "dubbed" and names no language, for a
// title whose original language is known and not English: its audio is then not
// the original. DUAL and MULTi keep their own reading; Multi-Subs is
// about subtitles.
func DubbedAway(p releasename.Result, original string) bool {
	return p.Has("dubbed") && !p.MoreAudio() && original != "" && !SameLanguage(original, "en")
}

// onlyOriginalWanted says the rules want no language besides the original, so a
// DubbedAway name can meet none of them.
func onlyOriginalWanted(r LanguageRule, original string) bool {
	return !slices.ContainsFunc(r.Wanted, func(l string) bool { return !SameLanguage(l, original) })
}
