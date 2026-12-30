package main

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/movies"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

type movieRankSlot struct {
	mediafiles.MovieGridSlot
	Download string
}

type movieRecord struct {
	mediafiles.MovieGridKey
	sortName                            string
	slots                               []movieRankSlot
	statuses                            movieStatuses
	folders                             map[int64]movieStatuses
	resolutions                         map[int]bool
	people                              map[int64]string
	askStates                           map[string]bool
	collection                          int64
	size                                int64
	rules                               string
	copy                                *mediafiles.TitleCopy
	copies, length, watched, mine, subs bool
}
type movieStatuses map[string]bool

func (s movieStatuses) mark(slot mediafiles.MovieGridSlot) {
	switch slot.State {
	case "better_wanted":
		s["better"] = true
	case "not_out_yet":
		s["not_out_yet"] = true
	case "wanted", "searching", "held", "chosen", "downloading", "stalled", "failed", "importing", "needs_a_decision", "rejected":
		s["missing"] = true
	}
	if slot.FileState == "missing" {
		s["file_missing"] = true
		return
	}
	if slot.State == "in_library" || slot.State == "better_wanted" {
		s["have"] = true
	}
}
func (s movieStatuses) matches(key string) bool { return key == "" || key == "all" || s[key] }

// Match the Library's article-stripped display name, including Unicode case expansion.
func movieSortName(name string) string {
	n := strings.TrimFunc(name, gridSpace)
	if i := strings.IndexFunc(n, gridSpace); i >= 0 && (strings.EqualFold(n[:i], "the") || strings.EqualFold(n[:i], "an") || strings.EqualFold(n[:i], "a")) {
		n = strings.TrimLeftFunc(n[i:], gridSpace)
	}
	return gridLower(n)
}

func gridSpace(r rune) bool { return (r != '\u0085' && unicode.IsSpace(r)) || r == '\ufeff' }
func gridLower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return cases.Lower(language.Und).String(s)
		}
	}
	return strings.ToLower(s)
}

func (m *movieRecord) rank() int {
	has := map[string]bool{}
	var active *movieRankSlot
	for i := range m.slots {
		s := &m.slots[i]
		has[s.State] = true
		if s.FileState != "" {
			has["file"] = true
		}
		if active == nil && (slices.Contains([]string{"sent", "queued", "downloading", "stalled", "paused"}, s.Download) || slices.Contains([]string{"chosen", "downloading", "stalled", "importing"}, s.State)) {
			active = s
		}
	}
	switch {
	case has["failed"]:
		return 0
	case has["needs_a_decision"]:
		return 1
	case active != nil:
		switch {
		case active.State == "stalled" || active.Download == "stalled":
			return 2
		case active.Download == "paused":
			return 6
		case active.State == "chosen" || active.Download == "queued" || active.Download == "sent":
			return 8
		default:
			return 7
		}
	case m.statuses["file_missing"]:
		return 3
	case has["better_wanted"]:
		return 5
	case has["file"] || has["in_library"] || has["no_hardlink"]:
		return 15
	case !m.Keep:
		return 12
	case m.askStates["approved"]:
		return 9
	case m.askStates["asked"]:
		return 10
	case m.askStates["turned_down"]:
		return 14
	case has["not_out_yet"] || has["waiting"]:
		return 11
	}
	return 4
}
func (m *movieRecord) number(key string) (float64, bool) {
	var d *time.Time
	switch key {
	case "added":
		d = &m.CreatedAt
	case "cinema":
		d = m.Cinema
	case "digital":
		d = m.Digital
	case "physical":
		d = m.Physical
	case "release":
		d = m.Digital
		if d == nil {
			d = m.Physical
		}
		if d == nil {
			d = m.Cinema
		}
	case "size":
		return float64(m.size), true
	case "year":
		if m.Year != nil {
			return float64(*m.Year), true
		}
	case "runtime":
		return float64(m.Runtime), m.Runtime != 0
	case "score":
		if m.Score != nil {
			return *m.Score, *m.Score > 0 && m.Votes >= 25
		}
	case "status":
		return float64(m.rank()), true
	}
	if d != nil && !d.IsZero() {
		ms := d.UnixMilli()
		return float64(ms), ms != 0
	}
	return 0, false
}

func (m *movieRecord) markSlot(s mediafiles.MovieGridSlot, manage bool) {
	if m.statuses == nil {
		m.statuses = movieStatuses{}
		m.folders = map[int64]movieStatuses{}
	}
	m.statuses.mark(s)
	if manage {
		if m.folders[s.FolderID] == nil {
			m.folders[s.FolderID] = movieStatuses{}
		}
		m.folders[s.FolderID].mark(s)
	}
}

func (a *handlers) movieFacts(r *http.Request, q url.Values, records []movieRecord, hasVisible, narrowed bool) (map[int64]string, error) {
	ctx := r.Context()
	db := a.s.Store.Reader(ctx)
	all := q.Get("mode") == "facets"
	selecting := q.Get("mode") == "ids"
	sortKey := q.Get("sort")
	manage := discover.SeesLibraryDetail(ctx)
	who, signed := webserver.From(ctx)
	names := map[int64]string{}
	if !hasVisible {
		return names, nil
	}
	if !manage {
		q.Del("folder")
		q.Del("codec")
	}
	if q.Get("requester") == "me" {
		q.Set("requester", strconv.FormatInt(who.UserID, 10))
	}
	canWatchAnyone := !signed || routeUsable(r, "GET /api/v1/library/watched-by-anyone") && a.kidMax(r).Max == ""
	if !canWatchAnyone || (q.Has("watched") && !mediaservers.WatchHistoryOn(ctx, db)) {
		q.Del("watched")
	}
	if len(records) == 0 {
		return names, nil
	}
	ids := make(map[int64]*movieRecord, len(records))
	var idList []int64
	if narrowed {
		idList = make([]int64, len(records))
	}
	for i := range records {
		ids[records[i].ID] = &records[i]
		if narrowed {
			idList[i] = records[i].ID
		}
	}
	var slotSelection mediafiles.TitleSelection
	kindSelection := mediafiles.SelectTitleKind("movie")
	if narrowed {
		slotSelection = mediafiles.SelectTitleIDList(idList)
		kindSelection = slotSelection
	}
	if all || q.Has("series") || q.Get("group") == "series" {
		sets, err := movies.ListCollections(ctx, db)
		if err != nil {
			return nil, err
		}
		for _, c := range sets {
			for _, id := range c.TitleIDs {
				if m := ids[id]; m != nil {
					m.collection = c.ID
					names[c.ID] = c.Name
				}
			}
		}
	}
	if all || selecting || sortKey == "status" || q.Has("folder") || q.Has("show") || q.Has("copies") || q.Has("resolution") || q.Has("length") || q.Get("kept") == "later" {
		slots, err := mediafiles.MovieGridSlots(ctx, db, slotSelection)
		if err != nil {
			return nil, err
		}
		var downloadStates map[int64]string
		if sortKey == "status" {
			var downloadIDs []int64
			for _, slot := range slots {
				if slot.DownloadID > 0 && ids[slot.TitleID] != nil {
					downloadIDs = append(downloadIDs, slot.DownloadID)
				}
			}
			downloadStates, err = downloads.StatesForIDs(ctx, db, downloadIDs)
			if err != nil {
				return nil, err
			}
		}
		for _, s := range slots {
			m := ids[s.TitleID]
			if m == nil {
				continue
			}
			m.markSlot(s, manage)
			if m.resolutions == nil {
				m.resolutions = map[int]bool{}
			}
			if sortKey == "status" {
				m.slots = append(m.slots, movieRankSlot{s, downloadStates[s.DownloadID]})
			}
			if s.FileState == "present" {
				if s.Resolution > 0 {
					m.resolutions[s.Resolution] = true
				}
				if !m.length && (all || q.Has("length")) {
					m.length = importer.LengthOff(map[string]any{"runtime_seconds": s.Runtime}, m.Runtime) != ""
				}
			}
		}
		if all || q.Has("copies") {
			first := map[int64]int64{}
			for _, s := range slots {
				if m := ids[s.TitleID]; m != nil && s.FileState == "present" {
					prev := first[m.ID]
					m.copies = m.copies || (prev != 0 && prev != s.VersionID)
					first[m.ID] = s.VersionID
				}
			}
			extras, err := discover.MovieExtraCopies(ctx, db, kindSelection)
			if err != nil {
				return nil, err
			}
			for id := range extras {
				if m := ids[id]; m != nil {
					m.copies = true
				}
			}
		}
	}
	if manage && (all || selecting || q.Has("codec")) {
		copies, err := mediafiles.TitleCopies(ctx, db, kindSelection)
		if err != nil {
			return nil, err
		}
		for id, c := range copies {
			if m := ids[id]; m != nil {
				m.copy = &c
			}
		}
	}
	if manage && sortKey == "rules" {
		rules, err := mediafiles.MovieGridRules(ctx, db, slotSelection)
		if err != nil {
			return nil, err
		}
		for id, v := range rules {
			if m := ids[id]; m != nil {
				m.rules = gridLower(v)
			}
		}
	}
	if sortKey == "size" {
		sizes, err := mediafiles.MovieGridSizes(ctx, db, slotSelection)
		if err != nil {
			return nil, err
		}
		for id, n := range sizes {
			if m := ids[id]; m != nil {
				m.size = n
			}
		}
	}
	if all || q.Has("requester") || sortKey == "status" {
		allAsks := !signed || who.Has(webserver.PermApprove)
		asks, err := a.s.Asks.LibraryMovieViews(ctx, allAsks, who.UserID)
		if err != nil {
			return nil, err
		}
		for _, ask := range asks {
			if ask.TitleID == nil {
				continue
			}
			m := ids[*ask.TitleID]
			if m == nil {
				continue
			}
			if m.people == nil {
				m.people = map[int64]string{}
				m.askStates = map[string]bool{}
			}
			m.askStates[ask.State] = true
			if strings.TrimSpace(ask.AskedBy.Name) != "" {
				m.people[ask.AskedBy.ID] = ask.AskedBy.Name
			}
			for _, p := range ask.People {
				if strings.TrimSpace(p.Name) != "" {
					m.people[p.ID] = p.Name
				}
			}
		}
	}
	if manage && a.partIsOn(parts.Subtitles) && (all || q.Has("subs")) {
		titles, err := subtitles.MissingTitlesFor(ctx, db, slotSelection)
		if err != nil {
			return nil, err
		}
		for _, t := range titles {
			if m := ids[t.ID]; m != nil {
				m.subs = true
			}
		}
	}
	if all || q.Has("mine") {
		if who.UserID != 0 {
			f, err := a.s.Asks.Following(ctx, who.UserID)
			if err != nil {
				return nil, err
			}
			for _, t := range f {
				if m := ids[t.TitleID]; m != nil {
					m.mine = true
				}
			}
			w, err := mediaservers.WatchedBy(ctx, db, who.UserID)
			if err != nil {
				return nil, err
			}
			for _, id := range w.Movies {
				if m := ids[id]; m != nil {
					m.mine = true
				}
			}
		}
	}
	if canWatchAnyone && (all || q.Has("watched")) {
		w, err := mediaservers.WatchedByAnyone(ctx, db)
		if err != nil {
			return nil, err
		}
		for _, id := range w.Titles {
			if m := ids[id]; m != nil {
				m.watched = true
			}
		}
	}
	return names, nil
}
