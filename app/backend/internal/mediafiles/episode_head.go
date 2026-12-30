package mediafiles

import (
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// minHead is how many letters and digits the first half of a name needs to
// tell an episode ("Chapter 1" does not).
const minHead = 10

// byHead is byName for a Release that gives only the first half of an
// episode's name: "For the Title of Strongest" for "For the Title of
// Strongest: Aoshi's New Conflict". It must be the first half of one
// episode only, in the numbered episode's season, and not be found in the
// numbered episode's own name.
func byHead(f releasename.NameForm, numbered *EpisodeRef, eps []EpisodeRef) (EpisodeRef, bool) {
	if numbered == nil || len([]rune(f.Whole)) < minHead || strings.Contains(sourceForm(numbered.Name).Plain, f.Plain) {
		return EpisodeRef{}, false
	}
	hit := -1
	for i, e := range eps {
		if !headIs(e, f) {
			continue
		}
		if hit >= 0 {
			return EpisodeRef{}, false // "Reunion: Part 1" and "Reunion: Part 2"
		}
		hit = i
	}
	if hit < 0 || eps[hit].Season != numbered.Season || !strings.HasPrefix(sourceForm(eps[hit].Name).Whole, f.Whole) {
		return EpisodeRef{}, false
	}
	return eps[hit], true
}

// headIs says f is the episode's name up to its ": ".
func headIs(e EpisodeRef, f releasename.NameForm) bool {
	head, _, ok := strings.Cut(e.Name, ": ")
	return ok && sourceForm(head).Plain == f.Plain
}
