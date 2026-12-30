package downloads

import (
	"errors"
	"log"
	"maps"
	"strings"
	"time"
)

// unconfirmedLogEvery is how long the same warning about the same send stays
// out of the log. The look-up itself runs every minute, for as long as nobody
// decides what became of the send.
const unconfirmedLogEvery = 24 * time.Hour

// warnKey is one reason one send could not be confirmed.
type warnKey struct {
	attempt int64
	why     string
}

// warnUnconfirmed logs that a send still has an unknown outcome, once a day for
// each reason. Reasons are kept apart rather than only the last one, so a
// Downloader that comes and goes does not log a line every time it does.
func (m *Manager) warnUnconfirmed(attempt int64, release, downloader string, err error) {
	why := firstLine(strings.ReplaceAll(err.Error(), "\n", "; "))
	key := warnKey{attempt, why}
	if unreachable(err) && !errors.Is(err, ErrAuth) {
		// Every way of not answering counts as one reason: a network error can name
		// another local port each time.
		key.why = errDownloaderUnavailable.Error()
	}
	now := m.now()
	m.mu.Lock()
	at, told := m.unconfirmed[key]
	if told = told && now.Sub(at) < unconfirmedLogEvery; !told {
		if m.unconfirmed == nil {
			m.unconfirmed = map[warnKey]time.Time{}
		}
		// Nothing says here that a send was settled, so entries go by age: each line
		// logged drops the ones a day old.
		maps.DeleteFunc(m.unconfirmed, func(_ warnKey, at time.Time) bool { return now.Sub(at) >= unconfirmedLogEvery })
		m.unconfirmed[key] = now
	}
	m.mu.Unlock()
	if !told {
		log.Printf("downloads: warning: could not confirm %q in %s: %s (HolyArrs keeps looking and logs this once a day)", release, downloader, why)
	}
}
