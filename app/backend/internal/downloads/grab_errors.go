package downloads

import (
	"context"
	"errors"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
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

// notAnNZB is a Source's answer to a Release link that is not a usable NZB: a
// page, a limit notice, a Newznab error or a broken file. Reading the link again
// at once gets the same answer and counts against the Source account (#2312),
// so the grab is not tried again. source marks a Newznab <error>, which is the
// Source speaking for itself, never the Release's fault.
type notAnNZB struct {
	msg    string
	source bool
}

func (e notAnNZB) Error() string { return e.msg }

// onlyNotNZB finds a non-NZB answer in err when it is why the grab failed:
// every Downloader that answered got it, the others did not answer at all.
func onlyNotNZB(err error) (notAnNZB, bool) {
	var g grabFailed
	if errors.As(err, &g) {
		var found notAnNZB
		seen := false
		for _, e := range g {
			if na, ok := onlyNotNZB(e); ok {
				if !seen {
					found, seen = na, true
				}
			} else if !unreachable(e) {
				return notAnNZB{}, false
			}
		}
		return found, seen
	}
	var na notAnNZB
	return na, errors.As(err, &na)
}

// endNotNZB ends a grab whose Source answered with something other than an NZB.
// Reading the link again at once gets the same answer and counts against the
// account (#2312), so the grab ends after one read. The first such answer may be
// a one-off (a limit page), so the Release is only passed over; a second one for
// the same Release on a later grab turns it down and the Slot is searched again.
// A Newznab error speaks for the Source and never turns the Release down.
func (m *Manager) endNotNZB(ctx context.Context, r *jobs.Run, relID int64, err error) bool {
	na, ok := onlyNotNZB(err)
	if !ok {
		return false
	}
	turnDown := !na.source && m.notNZBBefore(ctx, relID)
	m.giveUp(ctx, r.Job.Subject.ID, relID, err.Error(), turnDown, domain.Actor{Kind: "job", ID: r.Job.ID}, map[string]any{notNZBMark: true})
	r.SetResult(map[string]any{"not_sent": err.Error()})
	return true
}
