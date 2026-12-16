package metadata

import (
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
)

// View is what one person may see: a Kid's age-rating limit ("" for none)
// and the Library parts (movies, shows, music) hidden from them (#1346).
// The zero View sees everything.
type View struct {
	Max    string
	Hidden []string
}

// Limited says the View holds anything back.
func (v View) Limited() bool { return v.Max != "" || len(v.Hidden) > 0 }

// Hides says the kind (movie, show, artist, album, music...) is in a part
// hidden from the person.
func (v View) Hides(kind string) bool {
	p, ok := parts.ForTitleKind(kind)
	return ok && slices.Contains(v.Hidden, string(p))
}

// Allows says the person may see a title of that kind and rating.
func (v View) Allows(kind, rating string) bool {
	return !v.Hides(kind) && RatingAllows(v.Max, kind, rating)
}

// LibraryParts are the parts a person's Library access can hide.
var LibraryParts = []string{string(parts.Movies), string(parts.Shows), string(parts.Music)}

// CleanHidden keeps the known Library parts of a hidden list, once each,
// in order; unknown values drop.
func CleanHidden(in []string) []string {
	out := []string{}
	for _, p := range LibraryParts {
		if slices.Contains(in, p) {
			out = append(out, p)
		}
	}
	return out
}

// NoMusic says music stays out for the person: a Kid (music has no
// ratings) or Music hidden from them.
func (v View) NoMusic() bool { return v.Max != "" || v.Hides("artist") }

// HiddenKinds are the title kinds (movie, show, artist) of the hidden parts.
func (v View) HiddenKinds() []any {
	var out []any
	for _, k := range []string{"movie", "show", "artist"} {
		if v.Hides(k) {
			out = append(out, k)
		}
	}
	return out
}
