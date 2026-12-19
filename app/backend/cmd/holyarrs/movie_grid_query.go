package main

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"golang.org/x/text/unicode/norm"
)

// Accepted values are shared by the page, its navigation lookups and global counts.
var movieGridValues = map[string][]string{
	"kind":     {"movie"},
	"sort":     {"added", "status", "name", "year", "score", "release", "cinema", "digital", "physical", "size", "runtime", "rules"},
	"dir":      {"asc", "desc"},
	"mode":     {"ids", "facets"},
	"group":    {"series"},
	"missing":  {"only", "on", "off"},
	"show":     {"all", "missing", "gaps", "file_missing", "not_out_yet", "better", "have"},
	"kept":     {"on", "off", "later", "any"},
	"codec":    {"unknown", "h264", "hevc", "av1", "vp9", "mpeg2", "xvid", "vc1"},
	"subs":     {"missing"},
	"watched":  {"anyone"},
	"mine":     {"1"},
	"copies":   {"1"},
	"length":   {"off"},
	"complete": nil, "resolution": nil, "series": nil, "folder": nil, "requester": nil,
	"offset": nil, "limit": nil, "locate": nil, "letter": nil, "q": nil, "view": nil,
}

func gridQuery(q url.Values) (int, int, error) {
	for key, values := range q {
		allowed, ok := movieGridValues[key]
		if !ok {
			// Unknown parameters from plugins or older pages are ignored.
			delete(q, key)
			continue
		}
		if len(values) != 1 || len(allowed) > 0 && !slices.Contains(allowed, values[0]) {
			return 0, 0, errors.New("invalid grid parameter")
		}
		switch key {
		case "folder", "series", "resolution", "locate", "requester", "limit", "offset":
			if key == "requester" && (values[0] == "me" || values[0] == "anyone") {
				continue
			}
			n, e := strconv.Atoi(values[0])
			if e != nil || n < 0 || n == 0 && key != "offset" || key == "limit" && n > 100 {
				return 0, 0, errors.New("invalid " + key)
			}
		case "complete":
			if q.Get("group") != "series" || q.Get("missing") != "only" {
				return 0, 0, errors.New("complete requires the only-missing collection view")
			}
			for _, id := range strings.Split(values[0], ",") {
				n, e := strconv.ParseInt(id, 10, 64)
				if e != nil || n <= 0 {
					return 0, 0, errors.New("invalid complete collection")
				}
			}
		case "letter":
			if len(values[0]) != 1 || !strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ#", values[0]) {
				return 0, 0, errors.New("invalid letter")
			}
		case "q":
			if utf8.RuneCountInString(values[0]) > 256 {
				return 0, 0, mediafiles.ErrTitleSearchQuery
			}
		}
	}
	if q.Get("kind") != "movie" {
		return 0, 0, errors.New("expected movie kind")
	}
	off, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 96
	}
	return off, limit, nil
}

type movieFilter struct {
	show, kept, codec                   string
	folder, asker, collection           int64
	resolution                          int
	length, copies, subs, watched, mine bool
}

func movieFilterFor(q url.Values) movieFilter {
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	resolution, _ := strconv.Atoi(q.Get("resolution"))
	return movieFilter{show: q.Get("show"), kept: q.Get("kept"), codec: q.Get("codec"), folder: num("folder"), asker: num("requester"), collection: num("series"), resolution: resolution, length: q.Has("length"), copies: q.Has("copies"), subs: q.Has("subs"), watched: q.Has("watched"), mine: q.Has("mine")}
}
func (m *movieRecord) statusAt(folder int64) movieStatuses {
	if folder > 0 {
		return m.folders[folder]
	}
	return m.statuses
}
func (m *movieRecord) later() bool { return !m.Keep && !m.statuses["have"] }
func (f movieFilter) passes(m *movieRecord, skip string) bool {
	if skip != "folder" && f.folder != 0 && m.folders[f.folder] == nil {
		return false
	}
	if skip != "show" && skip != "folder" && !m.statusAt(f.folder).matches(f.show) {
		return false
	}
	if skip != "kept" && (f.kept == "later" && !m.later() || f.kept == "on" && !m.Keep || f.kept == "off" && m.Keep) {
		return false
	}
	return (skip == "requester" || f.asker == 0 || m.people[f.asker] != "") &&
		(skip == "series" || f.collection == 0 || m.collection == f.collection) &&
		(skip == "codec" || f.codec == "" || m.copy != nil && m.copy.Codec == f.codec) &&
		(skip == "resolution" || f.resolution == 0 || m.resolutions[f.resolution]) &&
		(skip == "length" || !f.length || m.length) &&
		(skip == "copies" || !f.copies || m.copies) &&
		(skip == "subs" || !f.subs || m.subs) &&
		(skip == "mine" || !f.mine || m.mine) &&
		(skip == "watched" || !f.watched || m.watched)
}

type movieFacetCounts struct {
	Status      map[string]int `json:"status"`
	Kept        map[string]int `json:"kept"`
	Askers      map[int64]int  `json:"askers"`
	Series      map[int64]int  `json:"series"`
	Folders     map[int64]int  `json:"folders"`
	Codecs      map[string]int `json:"codecs"`
	Resolutions map[int]int    `json:"resolutions"`
	Subs        int            `json:"subs"`
	Watched     int            `json:"watched"`
	Mine        int            `json:"mine"`
	Copies      int            `json:"copies"`
	Length      int            `json:"length"`
}

func movieFacets(records []*movieRecord, f movieFilter) (movieFacetCounts, []gridPerson) {
	c := movieFacetCounts{Status: map[string]int{}, Kept: map[string]int{"any": 0, "on": 0, "off": 0, "later": 0}, Askers: map[int64]int{}, Series: map[int64]int{}, Folders: map[int64]int{}, Codecs: map[string]int{}, Resolutions: map[int]int{}}
	for _, s := range movieGridValues["show"] {
		c.Status[s] = 0
	}
	people := map[int64]string{}
	for _, m := range records {
		for id, name := range m.people {
			people[id] = name
		}
		if f.passes(m, "show") {
			for _, s := range movieGridValues["show"] {
				if m.statusAt(f.folder).matches(s) {
					c.Status[s]++
				}
			}
		}
		if f.passes(m, "folder") {
			for id, s := range m.folders {
				if s.matches(f.show) {
					c.Folders[id]++
				}
			}
		}
		if f.passes(m, "kept") {
			c.Kept["any"]++
			if m.Keep {
				c.Kept["on"]++
			} else {
				c.Kept["off"]++
				if m.later() {
					c.Kept["later"]++
				}
			}
		}
		if f.passes(m, "requester") {
			for id := range m.people {
				c.Askers[id]++
			}
		}
		if m.collection > 0 && f.passes(m, "series") {
			c.Series[m.collection]++
		}
		if m.copy != nil && f.passes(m, "codec") {
			c.Codecs[m.copy.Codec]++
		}
		if f.passes(m, "resolution") {
			for n := range m.resolutions {
				c.Resolutions[n]++
			}
		}
		if m.subs && f.passes(m, "subs") {
			c.Subs++
		}
		if m.mine && f.passes(m, "mine") {
			c.Mine++
		}
		if m.copies && f.passes(m, "copies") {
			c.Copies++
		}
		if m.length && f.passes(m, "length") {
			c.Length++
		}
		if m.watched && f.passes(m, "watched") {
			c.Watched++
		}
	}
	askers := make([]gridPerson, 0, len(people))
	for id, n := range people {
		askers = append(askers, gridPerson{ID: id, Name: n})
	}
	slices.SortFunc(askers, func(a, b gridPerson) int { return cmp.Or(gridStringCompare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return c, askers
}

// JavaScript compares UTF-16 code units; UTF-8 byte ordering differs above the BMP.
func gridStringCompare(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		x, n := utf8.DecodeRuneInString(a)
		y, m := utf8.DecodeRuneInString(b)
		if x != y {
			if x > 0xffff {
				x, _ = utf16.EncodeRune(x)
			}
			if y > 0xffff {
				y, _ = utf16.EncodeRune(y)
			}
			if d := cmp.Compare(x, y); d != 0 {
				return d
			}
			return cmp.Compare(a[:n], b[:m])
		}
		a = a[n:]
		b = b[m:]
	}
	return cmp.Compare(len(a), len(b))
}
func orderMovies(ms []*movieRecord, q url.Values) {
	key := cmp.Or(q.Get("sort"), "added")
	dir := q.Get("dir")
	desc := dir == "desc" || dir == "" && !slices.Contains([]string{"status", "name", "rules"}, key)
	type sortVal struct {
		s  string
		n  float64
		ok bool
	}
	vals := make(map[int64]sortVal, len(ms))
	for _, m := range ms {
		v := sortVal{}
		switch key {
		case "rules":
			v.s = m.rules
			v.ok = v.s != ""
		case "name":
			v.s = m.sortName
			v.ok = true
		default:
			v.n, v.ok = m.number(key)
		}
		vals[m.ID] = v
	}
	slices.SortFunc(ms, func(x, y *movieRecord) int {
		a, b := vals[x.ID], vals[y.ID]
		if a.ok != b.ok {
			if a.ok {
				return -1
			}
			return 1
		}
		var d int
		if a.ok {
			if key == "rules" || key == "name" {
				d = gridStringCompare(a.s, b.s)
			} else {
				d = cmp.Compare(a.n, b.n)
			}
		}
		if desc {
			d = -d
		}
		if d != 0 {
			return d
		}
		return cmp.Or(gridStringCompare(x.sortName, y.sortName), cmp.Compare(x.ID, y.ID))
	})
}
func gridLetter(name string) string {
	for _, r := range norm.NFD.String(strings.TrimSpace(name)) {
		if r >= 0x300 && r <= 0x36f {
			continue
		}
		s := strings.ToUpper(string(r))
		if len(s) > 0 && s[0] >= 'A' && s[0] <= 'Z' {
			return s[:1]
		}
		break
	}
	return "#"
}
