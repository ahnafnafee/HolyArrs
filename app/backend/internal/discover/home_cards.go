package discover

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// homeAirDay is the day an episode airs (YYYY-MM-DD) and the time Home sends
// for it. A timed episode is shown on the server's local day and sent with
// its offset, so its first ten characters are that day. A day-only episode
// is stored at the start of its day (midnight UTC), so its own air day is
// used and sent as it is.
func homeAirDay(at string, timed bool, airDay string, loc *time.Location) (day, sent string) {
	t, err := time.Parse(time.RFC3339, at)
	switch {
	case timed && err == nil:
		t = t.In(loc)
		return t.Format("2006-01-02"), t.Format(time.RFC3339)
	case !timed && len(airDay) >= 10:
		return airDay[:10], airDay[:10]
	case !timed && err == nil:
		d := t.UTC().Format("2006-01-02")
		return d, d
	}
	return at[:min(len(at), 10)], at
}

// homeDayLabel writes a YYYY-MM-DD day as "Jan 2", or leaves it as it is.
func homeDayLabel(day string) string {
	if t, err := time.Parse("2006-01-02", day); err == nil {
		return t.Format("Jan 2")
	}
	return day
}

// homeNames puts the cards' movie and show names in the asking page's
// language, like the Library and Explore.
func (h *Handlers) homeNames(r *http.Request, rows ...[]HomeCard) {
	var ids []int64
	for _, cs := range rows {
		for _, c := range cs {
			if c.Kind == "movie" || c.Kind == "show" {
				ids = append(ids, c.TitleID)
			}
		}
	}
	names := h.localNames(r, ids)
	for _, cs := range rows {
		for i := range cs {
			if n, ok := names[cs[i].TitleID]; ok && (cs[i].Kind == "movie" || cs[i].Kind == "show") {
				cs[i].Name = n
			}
		}
	}
}

// homeShowLine says what is new on a show: the whole show, a whole season
// or some episodes of the season.
func homeShowLine(newShow bool, season, fresh, inSeason int) string {
	switch {
	case newShow:
		return "New show"
	case fresh > 1 && fresh >= inSeason:
		return fmt.Sprintf("Season %d added", season)
	case fresh == 1:
		return fmt.Sprintf("S%d · 1 new episode", season)
	default:
		return fmt.Sprintf("S%d · %d new episodes", season, fresh)
	}
}

// homeArtistLine names an artist's new albums: the album, or how many.
func homeArtistLine(n int, albums []homeAlbum) string {
	switch {
	case n == 1:
		return albums[0].Name
	case n > 1:
		return fmt.Sprintf("%d new albums", n)
	}
	return "New music"
}

// homeViewer is who looks at Home: a Kid, an owner (runs the Library) or
// a member, and whether they decide other people's asks.
type homeViewer struct {
	Owner, Approver, Kid bool
}

// homeHas says which rows the server already knows to be empty. A row the
// server does not fill (asks, approval) is listed and the web
// app hides it when it has nothing.
type homeHas struct {
	Empty                                          bool // nothing in the Library and nobody asked yet
	Attention, Arrived, NewSeason, Following, Soon bool
}

// homeRows is Home's row order for one viewer. Members never get the
// owner rows; a Kid gets only Just arrived, their asks and new seasons;
// an empty household gets one welcome card.
func homeRows(v homeViewer, has homeHas) []string {
	if has.Empty {
		return []string{homeWelcome}
	}
	var out []string
	add := func(row string, ok bool) {
		if ok {
			out = append(out, row)
		}
	}
	if v.Kid {
		add(homeArrived, has.Arrived)
		add(homeAsks, true)
		add(homeNewSeason, has.NewSeason)
		return out
	}
	add(homeAttention, v.Owner && has.Attention)
	add(homeArrived, has.Arrived)
	add(homeApproval, v.Approver)
	add(homeAsks, true)
	add(homeNewSeason, has.NewSeason)
	add(homeFollowing, has.Following)
	add(homeSoon, has.Soon)
	add(homeDiscover, true)
	return out
}

// homeAlbum is one new album on an artist's Just arrived card.
type homeAlbum struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Cover string `json:"cover"`
}

// HomeCard is one card on a Home row the server fills.
type HomeCard struct {
	Key      string      `json:"key"`
	Kind     string      `json:"kind"`
	TitleID  int64       `json:"title_id"`
	Name     string      `json:"name"`
	Year     *int        `json:"year,omitempty"`
	Line     string      `json:"line,omitempty"`
	Href     string      `json:"href"`
	Backdrop string      `json:"backdrop,omitempty"`
	Poster   string      `json:"poster,omitempty"`
	Logo     string      `json:"logo,omitempty"`
	Season   int         `json:"season,omitempty"`
	Albums   []homeAlbum `json:"albums,omitempty"`
	At       string      `json:"at,omitempty"`
}

type homeArt struct {
	backdrop, poster, logo string
}

func homeArtOf(backdrop, logo string, artwork sql.NullString) homeArt {
	a := homeArt{backdrop: backdrop, logo: logo}
	var posters []string
	if artwork.Valid && json.Unmarshal([]byte(artwork.String), &posters) == nil {
		if links := ArtworkLinks(posters); len(links) > 0 {
			a.poster = links[0]
		}
	}
	return a
}
