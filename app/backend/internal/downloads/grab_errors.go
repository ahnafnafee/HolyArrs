package downloads

import (
	"errors"
	"strings"
)

// staleGrab is a grab whose choice is gone: the Slot is no longer chosen for
// the Release. Retrying never helps.
type staleGrab struct{ msg string }

func (e staleGrab) Error() string { return e.msg }

func (staleGrab) Final() bool { return true }

func (e releaseRefused) Error() string { return e.msg }

func (releaseRefused) Final() bool { return true }

func (g grabFailed) Error() string {
	s := make([]string, len(g))
	for i, e := range g {
		s[i] = e.Error()
	}
	return strings.Join(s, "; ")
}

// linkRefused finds a refusal of the Release link's address in err, also
// inside the failures of several Downloaders.
func linkRefused(err error) (releaseRefused, bool) {
	var g grabFailed
	if errors.As(err, &g) {
		for _, e := range g {
			if rr, ok := linkRefused(e); ok {
				return rr, true
			}
		}
		return releaseRefused{}, false
	}
	var rr releaseRefused
	if errors.As(err, &rr) && (rr == errLinkLocal || rr == errLinkOtherLocal) {
		return rr, true
	}
	return releaseRefused{}, false
}

func (g grabFailed) Final() bool {
	for _, e := range g {
		var rr releaseRefused
		if !errors.As(e, &rr) {
			return false
		}
	}
	return len(g) > 0
}
