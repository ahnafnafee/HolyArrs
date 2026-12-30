package subtitles

import (
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites"
)

// Video holds what a candidate is scored against.
type Video struct {
	Kind        string // movie or episode
	Title       string
	Aliases     []string
	Year        int
	Season      int
	Episode     int
	ReleaseName string  // the File's release name, or its file name when it has none
	FPS         float64 // 0 when the video does not say
}

// What a comparison found. Unknown means one side does not say, which is not
// the same as the two disagreeing.
const (
	StateMatch    = "match"
	StateMismatch = "mismatch"
	StateUnknown  = "unknown"
)

// Part is one line of a score: what was compared, what was found and how many
// points it gave. Scores saved by older versions have no State.
type Part struct {
	Name    string `json:"name"`
	Points  int    `json:"points"`
	Matched bool   `json:"matched"`
	State   string `json:"state,omitempty"`
}

// Score is a candidate's points out of 100 and the parts behind them. Refused
// says why a candidate can never be picked automatically, such as a wrong
// title, a wrong episode or an unwanted forced track. A refused Total is 0.
type Score struct {
	Total   int    `json:"total"`
	Parts   []Part `json:"parts"`
	Refused string `json:"refused,omitempty"`
}

// weights holds the points for each scored part as {episode, movie}. Each
// column sums to 100. Source and edition say more about timing than the
// picture size, and the codecs say nothing about it, so they are not scored.
var weights = map[string][2]int{
	"name":       {46, 34},
	"year":       {22, 16},
	"season":     {10, 0},
	"episode":    {10, 0},
	"group":      {4, 20},
	"source":     {4, 14},
	"resolution": {0, 1},
	"edition":    {0, 6},
	"as_wished":  {2, 3},
	"sync":       {2, 6},
}

var partOrder = []string{"name", "year", "season", "episode", "group", "source", "resolution", "edition", "as_wished", "sync"}

func weight(kind, part string) int {
	if kind == "episode" {
		return weights[part][0]
	}
	return weights[part][1]
}

// Limits on how much work one site answer may cause while scoring.
const (
	MaxReleaseNames      = 50  // release names scored for each candidate
	MaxCandidatesPerSite = 500 // candidates scored for each site in one search
)

// ScoreCandidate scores one candidate for one wanted language. It reads only
// the first MaxReleaseNames release names so a large answer stays cheap.
func ScoreCandidate(v Video, w Want, c sites.Candidate) Score {
	found := map[string]string{} // a part with no entry is unknown
	refuse := func(why string) Score {
		return Score{Refused: why, Parts: []Part{}}
	}
	if c.Forced != w.Forced {
		return refuse("forced does not match the wish")
	}
	show := v.Kind == "episode"
	vr := releasename.Parse(v.ReleaseName, releasename.Hints{Show: show})

	// Keep the candidate's release name that matches the most release parts.
	var best releasename.Result
	bestN, exact := -1, false
	for _, name := range c.ReleaseNames[:min(len(c.ReleaseNames), MaxReleaseNames)] {
		if len(name) > 512 {
			continue
		}
		if foldName(name) == foldName(v.ReleaseName) && foldName(name) != "" {
			exact = true
		}
		r := releasename.Parse(name, releasename.Hints{Show: show})
		n := 0
		for p, state := range compareReleases(vr, r) {
			if state == StateMatch {
				n += weight(v.Kind, p)
			}
		}
		if n > bestN {
			best, bestN = r, n
		}
	}

	// Title name.
	name := c.Title
	if name == "" && bestN >= 0 {
		name = best.Title.Value
	}
	switch {
	case c.MatchedByID:
		found["name"] = StateMatch
	case name != "":
		if !sameTitle(name, v.Title, v.Aliases) {
			return refuse("wrong title")
		}
		found["name"] = StateMatch
	}
	// Year.
	year := c.Year
	if year == 0 && bestN >= 0 && best.Year.Conf != releasename.Unknown {
		year = best.Year.Value
	}
	switch {
	case year != 0 && v.Year != 0 && year != v.Year && !c.MatchedByID:
		return refuse("wrong year")
	case c.MatchedByID, year != 0 && year == v.Year:
		found["year"] = StateMatch
	}
	// Season and episode.
	if show {
		se, ep := c.Season, c.Episode
		if se == 0 && bestN >= 0 && best.Show != nil && len(best.Show.Seasons) == 1 {
			se = best.Show.Seasons[0]
		}
		if ep == 0 && bestN >= 0 && best.Show != nil && len(best.Show.Episodes) > 0 {
			ep = best.Show.Episodes[0]
			if slices.Contains(best.Show.Episodes, v.Episode) {
				ep = v.Episode
			}
		}
		if (se != 0 && se != v.Season) || (ep != 0 && ep != v.Episode) {
			return refuse("wrong episode")
		}
		if se != 0 {
			found["season"] = StateMatch
		}
		if ep != 0 {
			found["episode"] = StateMatch
		}
	}
	// Release parts.
	if bestN >= 0 {
		maps.Copy(found, compareReleases(vr, best))
	}
	// Frame rate, when both sides say.
	if c.FPS > 0 && v.FPS > 0 {
		found["sync"] = StateMismatch
		if math.Abs(c.FPS-v.FPS) < 0.01 {
			found["sync"] = StateMatch
		}
	}
	if c.Corrected {
		found["sync"] = StateMatch
	}
	// Our own release name, or a subtitle the site found by this file's hash,
	// was made for this very copy.
	if exact || c.HashMatch {
		for _, p := range []string{"group", "source", "resolution", "edition"} {
			found[p] = StateMatch
		}
	}
	if c.HashMatch {
		found["sync"] = StateMatch
	}
	// Hearing impaired as wanted. Forced was already checked above.
	wished := w.HearingImpaired == HIEither || c.HearingImpaired == (w.HearingImpaired == HIOnly)
	found["as_wished"] = StateMismatch
	if wished {
		found["as_wished"] = StateMatch
	}

	s := Score{Parts: []Part{}}
	if c.HashMatch {
		s.Parts = append(s.Parts, Part{Name: "hash", Matched: true, State: StateMatch})
	}
	for _, p := range partOrder {
		pts := weight(v.Kind, p)
		if pts == 0 {
			continue
		}
		state := found[p]
		if state == "" {
			state = StateUnknown
		}
		part := Part{Name: p, Matched: state == StateMatch, State: state}
		switch {
		case part.Matched:
			part.Points = pts
		case state == StateUnknown && p == "sync":
			// Many sites never give a frame rate, so not knowing it sits
			// halfway between the right one and the wrong one.
			part.Points = pts / 2
		}
		s.Total += part.Points
		s.Parts = append(s.Parts, part)
	}
	return s
}

// compareReleases says how two parsed names compare on each release part. A
// part is left out when it cannot be told.
func compareReleases(v, c releasename.Result) map[string]string {
	out := map[string]string{}
	set := func(part string, known, same bool) {
		switch {
		case !known:
		case same:
			out[part] = StateMatch
		default:
			out[part] = StateMismatch
		}
	}
	set("group", v.Group.Value != "" && c.Group.Value != "", strings.EqualFold(v.Group.Value, c.Group.Value))
	set("source", v.Source.Value != "" && c.Source.Value != "", v.Source.Value == c.Source.Value)
	set("resolution", v.Resolution.Value != 0 && c.Resolution.Value != 0, v.Resolution.Value == c.Resolution.Value)
	// Two names without an edition are both the plain cut. An edition on one
	// side only says nothing about the other.
	if len(v.Edition) == 0 && len(c.Edition) == 0 {
		out["edition"] = StateMatch
	}
	set("edition", len(v.Edition) > 0 && len(c.Edition) > 0,
		slices.ContainsFunc(v.Edition, func(e string) bool {
			return slices.ContainsFunc(c.Edition, func(o string) bool { return releasename.IsEdition(e, o) || releasename.IsEdition(o, e) })
		}))
	return out
}

func foldName(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func sameTitle(name, title string, aliases []string) bool {
	n := foldName(name)
	if n == "" {
		return false
	}
	for _, t := range append([]string{title}, aliases...) {
		if foldName(t) == n {
			return true
		}
	}
	return false
}

// Scored is a candidate paired with its score.
type Scored struct {
	sites.Candidate
	Score    Score `json:"score"`
	Priority int   `json:"-"` // site priority, lower goes first
	Order    int   `json:"-"` // position of the site in the list
}

// Rank sorts candidates best first by score, then file hash match, trust, site priority, most
// downloads and site order. Refused candidates always sort last.
func Rank(cs []Scored) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if (a.Score.Refused == "") != (b.Score.Refused == "") {
			return a.Score.Refused == ""
		}
		if a.Score.Total != b.Score.Total {
			return a.Score.Total > b.Score.Total
		}
		if a.HashMatch != b.HashMatch {
			return a.HashMatch
		}
		if a.Trusted != b.Trusted {
			return a.Trusted
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.Downloads != b.Downloads {
			return a.Downloads > b.Downloads
		}
		return a.Order < b.Order
	})
}
