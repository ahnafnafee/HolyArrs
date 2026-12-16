package sources

import domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

// A Source can be kept back: movie, episode, season and album searches ask it
// only when the other Sources give no Release to take, or none of them
// answers. That spares a Source with a small daily allowance. Release checks
// and a list opened in Choose a release ask every Source.
const extraOnlyIfEmpty = "only_if_empty"

func onlyIfEmpty(src domain.Source) bool { return src.Extra[extraOnlyIfEmpty] == "1" }

// askPass says which Sources one askAll takes.
type askPass int

const (
	askEvery askPass = iota
	askFirst         // all but the kept-back Sources
	askKept          // only the kept-back Sources
)

func (p askPass) takes(src domain.Source) bool {
	return p == askEvery || onlyIfEmpty(src) == (p == askKept)
}

// asked is what the askAll calls of one pass brought back together.
type asked struct {
	found    []found
	failures []string
	answered int
	skipped  []skippedSource
	note     string
}

// and joins the kept-back pass onto the first one.
func (a asked) and(b asked) asked {
	a.found = append(a.found, b.found...)
	a.failures = append(a.failures, b.failures...)
	a.skipped = append(a.skipped, b.skipped...)
	a.answered += b.answered
	if a.note == "" {
		a.note = b.note
	}
	return a
}
