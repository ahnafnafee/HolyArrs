package importer

import (
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// withSwappedName gives the movie's other names, with the grabbed release's
// name added when that is the movie's own name with its two halves swapped
// ("Robby Muller Living The Light" for "Living the Light: Robby Müller"). The
// release must give the movie's year, and must not match another movie in the
// library. Its files then match like those of any grab.
func withSwappedName(t Target) []string {
	if t.ReleaseName == "" || t.Year == 0 {
		return t.Aliases
	}
	p := releasename.Parse(t.ReleaseName, releasename.Hints{})
	if p.Year.Value != t.Year || !halvesSwapped(p.Title.Value, append([]string{t.TitleName}, t.Aliases...)) ||
		mediafiles.MatchTitle(p, t.Others).Title != nil {
		return t.Aliases
	}
	return append(slices.Clone(t.Aliases), p.Title.Value)
}

// halvesSwapped reports a title that is one of names cut in two at any word,
// with the second half first. The words of each half keep their order, so
// "Movie 2 Part 1" is not "Movie 1: Part 2". Two words, articles aside, are too
// few to tell: "School Night" is another film than "Night School".
func halvesSwapped(title string, names []string) bool {
	want := noArticles(title)
	return strings.Count(want, " ") >= 2 && slices.ContainsFunc(names, func(n string) bool {
		return slices.ContainsFunc(releasename.NameForms(n), func(f string) bool {
			f = noArticles(f)
			return f != want && len(f) == len(want) && strings.Contains(" "+f+" "+f+" ", " "+want+" ")
		})
	})
}

// noArticles is a clean name without its articles: the one that starts a name
// is dropped when names are cleaned, and a swap puts it in the middle.
func noArticles(name string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(releasename.CleanName(name)), func(w string) bool {
		return w == "the" || w == "a" || w == "an"
	}), " ")
}
