package discover

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// The feed's window around today, in days.
const (
	feedBack  = 30
	feedAhead = 90
)

// cinemaMark tells a movie's cinema day from its release at home in any
// language.
const cinemaMark = " \U0001F39F\uFE0F"

// calendarFeed answers GET /api/v1/calendar.ics: the Calendar as events for
// calendar apps (episodes with a known air time at that time, the rest all
// day). It takes the Calendar's titles filter, and
// follows=mine for only what the person follows. An event holds a name, a
// date and a link to its page, nothing about people or files.
func (h *Handlers) calendarFeed(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	titles, ok := CalendarTitles(q.Get("titles"))
	if !ok {
		webserver.Fail(w, http.StatusBadRequest, "titles must be all, movies, shows or music")
		return
	}
	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	rows, _, _, err := h.calendarDates(r, today.AddDate(0, 0, -feedBack), today.AddDate(0, 0, feedAhead), titles)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if q.Get("follows") == "mine" {
		kept := rows[:0]
		for _, e := range rows {
			if e.Following {
				kept = append(kept, e)
			}
		}
		rows = kept
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="holyarrs.ics"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write([]byte(feed(rows, pageBase(r), now)))
}

// pageBase is the address the app was reached at, for links back to it.
func pageBase(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + webserver.URLBaseFrom(r.Context())
}

func feed(rows []calendarRow, base string, now time.Time) string {
	var b strings.Builder
	line := func(s string) { writeFolded(&b, s) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//HolyArrs//Calendar//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("X-WR-CALNAME:HolyArrs")
	line("REFRESH-INTERVAL;VALUE=DURATION:PT6H")
	line("X-PUBLISHED-TTL:PT6H")
	stamp := now.Format("20060102T150405Z")
	seen := map[string]bool{}
	for _, e := range rows {
		day := feedDay(e)
		summary, id, page := e.Name, "", "/library/"+strconv.FormatInt(e.TitleID, 10)
		switch e.Kind {
		case "episode":
			season, episode := number(e.Season), number(e.Episode)
			summary = fmt.Sprintf("%s S%02dE%02d", e.Name, season, episode)
			id = "episode-" + strconv.FormatInt(e.ItemID, 10)
			if e.TitleID == 0 { // a followed show not in the Library yet
				id = fmt.Sprintf("show-%s-%d-%d", e.TMDB, season, episode)
				page = "/title/show/" + url.PathEscape(e.TMDB)
			}
		case "album":
			summary = e.Name + " - " + e.Album
			id = "album-" + strconv.FormatInt(e.PartID, 10)
			page += "/albums/" + strconv.FormatInt(e.PartID, 10)
		default:
			// One date per movie, as on the Calendar page: the first day it
			// is out at home, else its cinema day. The id stays when the day
			// moves, so the calendar app moves the event.
			if e.HomeDate != nil && !e.HomeDate.UTC().Truncate(24*time.Hour).Equal(day.Truncate(24*time.Hour)) {
				continue
			}
			if e.Kind == "cinema" && e.HomeDate == nil {
				summary += cinemaMark
			}
			id = "movie-" + strconv.FormatInt(e.TitleID, 10)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		link := base + page
		line("BEGIN:VEVENT")
		line("UID:" + id + "@holyarrs")
		line("DTSTAMP:" + stamp)
		if e.Kind == "episode" && e.Timed {
			// A known air time is a timed event in UTC; each calendar app
			// shows it in its own time zone.
			length := time.Duration(e.Runtime) * time.Minute
			if length <= 0 {
				length = time.Hour
			}
			line("DTSTART:" + e.Date.UTC().Format("20060102T150405Z"))
			line("DTEND:" + e.Date.UTC().Add(length).Format("20060102T150405Z"))
		} else {
			line("DTSTART;VALUE=DATE:" + day.Format("20060102"))
			line("DTEND;VALUE=DATE:" + day.AddDate(0, 0, 1).Format("20060102"))
		}
		line("SUMMARY:" + icsText(summary))
		text := link
		if e.EpisodeName != "" {
			text = e.EpisodeName + "\n" + link
		}
		line("DESCRIPTION:" + icsText(text))
		line("URL:" + link)
		line("TRANSP:TRANSPARENT")
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return b.String()
}

// feedDay is the day the Calendar page puts an entry on: a timed episode on
// the server's own day, else its air or release day.
func feedDay(e calendarRow) time.Time {
	if e.Kind == "episode" {
		if e.Timed {
			return e.Date.In(time.Local)
		}
		if d, err := time.Parse("2006-01-02", e.AirDay); err == nil {
			return d
		}
	}
	return e.Date.UTC()
}

func number(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

var icsEscapes = strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\n", "\\n", "\r", "\\n")

// icsText escapes a text value (RFC 5545 3.3.11).
func icsText(s string) string { return icsEscapes.Replace(s) }

// writeFolded writes one content line, folded at 75 bytes without cutting a
// character (RFC 5545 3.1).
func writeFolded(b *strings.Builder, s string) {
	for limit := 75; len(s) > limit; limit = 74 {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut] + "\r\n ")
		s = s[cut:]
	}
	b.WriteString(s + "\r\n")
}
