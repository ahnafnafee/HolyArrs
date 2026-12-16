package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// supersubtitles reads feliratok.eu (SuperSubtitles), which offers Hungarian
// and English subtitles for shows and movies without an account. Shows resolve
// their show id via action=autoname and then read the season's HTML table
// (which lists both per-episode files and season packs); movies search the
// film tab directly. Season zips and rars are unpacked on Download so only the
// asked episode is kept.
type supersubtitles struct {
	c *client

	mu    sync.Mutex
	shows map[string]string // folded title and year -> numeric show id
}

// ssMinGap keeps the site's load gentle whatever the site row says.
var ssMinGap = 2 * time.Second

func newSuperSubtitles(c *client) *supersubtitles {
	c.keyHeader = ""
	c.userAgent = browserAgent
	if g := int(ssMinGap / time.Millisecond); c.cfg.GapMS < g {
		c.cfg.GapMS = g
	}
	if h := strings.ToLower(c.base.Hostname()); h == "www.feliratok.eu" || (c.base.Scheme == "http" && h == "feliratok.eu") {
		u := *c.base
		u.Scheme = "https"
		u.Host = "feliratok.eu"
		c.base = &u
	}
	return &supersubtitles{c: c, shows: map[string]string{}}
}

var (
	ssShowYear  = regexp.MustCompile(`\s*\(\s*([0-9]{4})\s*\)\s*$`)
	ssEpisodeRe = regexp.MustCompile(`(?i)\s+-\s+([0-9]{1,3})\s*[x×]\s*([0-9]{1,4})(?:\s+-\s+.*)?$`)
	ssSeasonRe  = regexp.MustCompile(`(?i)\s*\(\s*Season\s+([0-9]{1,3})\s*\)\s*$`)
	ssParenRe   = regexp.MustCompile(`\(([^()]*)\)`)
	ssAkaRe     = regexp.MustCompile(`(?i)^aka\.?\s+`)
	ssDigitsRe  = regexp.MustCompile(`^[0-9]{1,15}$`)
)

// ssLangs maps Hungarian language names shown in <small> to our language codes.
var ssLangs = map[string]string{
	"magyar":   "hu",
	"angol":    "en",
	"német":    "de",
	"francia":  "fr",
	"spanyol":  "es",
	"olasz":    "it",
	"orosz":    "ru",
	"lengyel":  "pl",
	"cseh":     "cs",
	"szlovák":  "sk",
	"román":    "ro",
	"holland":  "nl",
	"portugál": "pt",
}

func ssLang(name string) string {
	return ssLangs[strings.ToLower(strings.TrimSpace(name))]
}

type ssAutoEntry struct {
	Name string `json:"name"`
	ID   string
}

func ssSplitNameYear(s string) (string, int) {
	s = strings.TrimSpace(s)
	year := 0
	if m := ssShowYear.FindStringSubmatch(s); m != nil {
		year, _ = strconv.Atoi(m[1])
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	}
	return s, year
}

func (s *supersubtitles) showID(ctx context.Context, title string, year int) (string, error) {
	key := strings.ToLower(strings.TrimSpace(title)) + "|" + strconv.Itoa(year)
	s.mu.Lock()
	if id, ok := s.shows[key]; ok {
		s.mu.Unlock()
		return id, nil
	}
	s.mu.Unlock()

	terms := []string{strings.TrimSpace(title)}
	if noApos := strings.ReplaceAll(terms[0], "'", ""); noApos != terms[0] && noApos != "" {
		terms = append(terms, noApos)
	}
	for _, term := range terms {
		q := url.Values{"action": {"autoname"}, "nyelv": {"0"}, "term": {term}}
		b, err := s.c.get(ctx, "/index.php?"+q.Encode(), "application/json, */*;q=0.5", addic7edMaxPage, true)
		if err != nil {
			return "", err
		}
		if len(bytes.TrimSpace(b)) == 0 {
			continue
		}
		var entries []ssAutoEntry
		if err := json.Unmarshal(b, &entries); err != nil {
			continue
		}
		if id := ssMatchShow(entries, title, year); id != "" {
			s.mu.Lock()
			s.shows[key] = id
			s.mu.Unlock()
			return id, nil
		}
	}
	return "", nil
}

func ssMatchShow(entries []ssAutoEntry, title string, year int) string {
	fallback := ""
	for _, e := range entries {
		id := strings.TrimSpace(e.ID)
		if !ssDigitsRe.MatchString(id) {
			continue
		}
		name, y := ssSplitNameYear(e.Name)
		if !ssNameMatches(name, title) {
			continue
		}
		if year > 0 && y > 0 {
			if y == year {
				return id
			}
			continue
		}
		if fallback == "" {
			fallback = id
		}
	}
	return fallback
}

// ssNameMatches says whether a name as the site lists it is the asked title.
// The site often adds the original title or a country in brackets, as in
// "Parasite (Gisaengchung)", "Dark Angel (UK)" or "Bound by Honor (aka. Blood
// In Blood Out)", so the name without its brackets and each bracketed name
// count too.
func ssNameMatches(name, title string) bool {
	if sameName(name, title) {
		return true
	}
	if !strings.Contains(name, "(") {
		return false
	}
	if sameName(ssParenRe.ReplaceAllString(name, " "), title) {
		return true
	}
	for _, m := range ssParenRe.FindAllStringSubmatch(name, -1) {
		if sameName(ssAkaRe.ReplaceAllString(strings.TrimSpace(m[1]), ""), title) {
			return true
		}
	}
	return false
}

type ssRow struct {
	id       string
	lang     string
	magyar   string
	eredeti  string
	uploader string
	fnev     string
}

// ssRows parses <tr id="vilagit"> rows from a feliratok.eu search page.
// Each row has a nested <table> inside its first <td>, so tableDepth tracks
// only the outer row's cells.
func ssRows(b []byte) []ssRow {
	var out []ssRow
	inRow := false
	nestedTable := 0
	cellIdx := -1
	inTD := false
	inSmall := false
	inMagyar := false
	inEredeti := false
	var cur ssRow
	var cellText strings.Builder

	flush := func() {
		if inRow && cur.id != "" && cur.lang != "" && len(out) < addic7edMaxRows {
			out = append(out, cur)
		}
		inRow = false
		nestedTable = 0
		cellIdx = -1
		inTD = false
		inSmall = false
		inMagyar = false
		inEredeti = false
		cur = ssRow{}
		cellText.Reset()
	}

	tokens(b, func(t token) {
		switch {
		case t.tag == "tr" && !t.end && !inRow:
			if strings.EqualFold(attr(t.attrs, "id"), "vilagit") {
				inRow = true
				nestedTable = 0
				cellIdx = -1
				cur = ssRow{}
			}
		case !inRow:
			return
		case t.tag == "table" && !t.end:
			nestedTable++
		case t.tag == "table" && t.end && nestedTable > 0:
			nestedTable--
		case t.tag == "tr" && t.end && nestedTable == 0:
			flush()
		case t.tag == "td" && !t.end && nestedTable == 0:
			cellIdx++
			inTD = true
			cellText.Reset()
		case t.tag == "td" && t.end && nestedTable == 0:
			if cellIdx == 3 && cur.uploader == "" {
				cur.uploader = strings.TrimSpace(cellText.String())
			}
			inTD = false
			inSmall = false
			inMagyar = false
			inEredeti = false
		case nestedTable > 0 || !inTD:
			return
		case t.tag == "small" && !t.end:
			inSmall = true
		case t.tag == "small" && t.end:
			inSmall = false
		case t.tag == "div" && !t.end:
			cls := strings.ToLower(strings.TrimSpace(attr(t.attrs, "class")))
			if cls == "magyar" {
				inMagyar = true
			} else if cls == "eredeti" {
				inEredeti = true
			}
		case t.tag == "div" && t.end:
			inMagyar = false
			inEredeti = false
		case t.tag == "a" && !t.end:
			href := attr(t.attrs, "href")
			if id, fnev, ok := ssParseDownloadHref(href); ok {
				cur.id = id
				cur.fnev = fnev
			}
		case t.tag == "" && t.text != "":
			switch {
			case inSmall && cur.lang == "":
				if l := ssLang(t.text); l != "" {
					cur.lang = l
				}
			case inMagyar:
				cur.magyar += t.text
			case inEredeti:
				cur.eredeti += t.text
			case cellIdx == 3:
				cellText.WriteString(t.text)
			}
		}
	})
	flush()
	return out
}

func ssParseDownloadHref(href string) (id, fnev string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", "", false
	}
	if u.Host != "" {
		return "", "", false
	}
	q := u.Query()
	if q.Get("action") != "letolt" {
		return "", "", false
	}
	id = strings.TrimSpace(q.Get("felirat"))
	if !ssDigitsRe.MatchString(id) {
		return "", "", false
	}
	return id, strings.TrimSpace(q.Get("fnev")), true
}

// ssSplitEredeti extracts the base title (with trailing release list removed)
// and the comma-separated release list from <div class="eredeti">.
// Examples:
//
//	"Inception (2010) (NF.WEBRip)"
//	"Nine to Six - 1x06 - Episode 6 (WEB.1080p-GRACE, AMZN.WEB-DL.1080p-playWEB)"
//	"Severance (Season 1) (BDRip-BORDURE, 1080p-Silence)"
func ssSplitEredeti(eredeti string) (head string, releases []string) {
	s := strings.TrimSpace(eredeti)
	if s == "" {
		return "", nil
	}
	if strings.HasSuffix(s, ")") {
		if i := strings.LastIndex(s, "("); i > 0 {
			inner := strings.TrimSpace(s[i+1 : len(s)-1])
			before := strings.TrimSpace(s[:i])
			if inner != "" && !ssDigitsRe.MatchString(inner) && !strings.HasPrefix(strings.ToLower(inner), "season ") {
				for _, part := range strings.Split(inner, ",") {
					if r := strings.TrimSpace(part); r != "" {
						releases = append(releases, clip(r))
					}
				}
				return before, releases
			}
		}
	}
	return s, nil
}

func ssFormat(fnev string) string {
	switch strings.ToLower(path.Ext(fnev)) {
	case ".ass":
		return "ass"
	case ".ssa":
		return "ssa"
	case ".vtt":
		return "vtt"
	case ".sub":
		return "sub"
	default:
		return "srt"
	}
}

func (s *supersubtitles) Search(ctx context.Context, q Query) ([]Candidate, error) {
	if strings.TrimSpace(q.Title) == "" {
		return nil, nil
	}
	if q.Kind != "movie" && (q.Kind != "episode" || q.Season <= 0 || q.Episode <= 0) {
		return nil, nil
	}
	langs := wantedLangs(q.Languages)
	if len(langs) == 0 {
		return nil, nil
	}

	var pagePath string
	if q.Kind == "episode" {
		sid, err := s.showID(ctx, q.Title, q.Year)
		if err != nil || sid == "" {
			return nil, err
		}
		v := url.Values{
			"sid":           {sid},
			"complexsearch": {"true"},
			"evad":          {strconv.Itoa(q.Season)},
			"tab":           {"all"},
		}
		pagePath = "/index.php?" + v.Encode()
	} else {
		v := url.Values{
			"search":      {strings.TrimSpace(q.Title)},
			"soriSorszam": {""},
			"nyelv":       {""},
			"tab":         {"film"},
		}
		pagePath = "/index.php?" + v.Encode()
	}

	b, err := s.c.getPage(ctx, pagePath, nil, true)
	if err != nil || len(b) == 0 {
		return nil, err
	}

	var out []Candidate
	for _, r := range ssRows(b) {
		if !langWanted(langs, r.lang) || len(out) >= addic7edMaxRows {
			continue
		}
		head, releases := ssSplitEredeti(r.eredeti)
		forced := strings.Contains(strings.ToLower(r.magyar), "szinkronoshoz") ||
			strings.Contains(strings.ToLower(r.fnev), "forced")

		if q.Kind == "movie" {
			name, y := ssSplitNameYear(head)
			if !ssNameMatches(name, q.Title) {
				continue
			}
			if q.Year > 0 && y > 0 && (y < q.Year-1 || y > q.Year+1) {
				continue
			}
			c := Candidate{
				Site:         s.c.cfg.Name,
				Key:          r.id,
				Language:     r.lang,
				Forced:       forced,
				ReleaseNames: releases,
				Title:        q.Title,
				Year:         y,
				Uploader:     clip(r.uploader),
				Format:       ssFormat(r.fnev),
				Link:         "/index.php?action=letolt&felirat=" + r.id,
			}
			if c.Year == 0 {
				c.Year = q.Year
			}
			out = append(out, c)
			continue
		}

		if !ssCoversEpisode(head, r.fnev, q.Season, q.Episode) {
			continue
		}
		out = append(out, Candidate{
			Site:         s.c.cfg.Name,
			Key:          r.id + "#" + strconv.Itoa(q.Episode),
			Language:     r.lang,
			Forced:       forced,
			ReleaseNames: releases,
			Title:        q.Title,
			Year:         q.Year,
			Season:       q.Season,
			Episode:      q.Episode,
			Uploader:     clip(r.uploader),
			Format:       ssFormat(r.fnev),
			Link:         "/index.php?action=letolt&felirat=" + r.id,
		})
	}
	return out, nil
}

func ssCoversEpisode(head, fnev string, season, episode int) bool {
	if m := ssEpisodeRe.FindStringSubmatch(head); m != nil {
		sn, _ := strconv.Atoi(m[1])
		ep, _ := strconv.Atoi(m[2])
		return sn == season && ep == episode
	}
	if m := ssSeasonRe.FindStringSubmatch(head); m != nil {
		sn, _ := strconv.Atoi(m[1])
		return sn == season
	}
	if sn, ep, ok := tlWho(fnev); ok {
		return sn == season && (ep == 0 || ep == episode)
	}
	return false
}

func (s *supersubtitles) Download(ctx context.Context, c Candidate) ([]byte, error) {
	id, epStr, hasEp := strings.Cut(c.Key, "#")
	if !ssDigitsRe.MatchString(id) {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site sent a link HolyArrs cannot follow"}
	}
	episode := c.Episode
	if hasEp {
		if n, err := strconv.Atoi(epStr); err == nil && n > 0 {
			episode = n
		}
	}
	raw, err := s.c.ref("/index.php?action=letolt&felirat=" + id)
	if err != nil {
		return nil, err
	}
	b, err := s.c.do(ctx, http.MethodGet, raw, nil, map[string]string{"Referer": s.c.base.String() + "/index.php"}, "", maxDownloadBody, false)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(b, []byte("PK\x03\x04")) || bytes.HasPrefix(b, []byte("Rar!")) {
		z, err := tlAsZip(b)
		if err != nil {
			return nil, err
		}
		if episode > 0 {
			return tlPickEpisode(z, c.Season, episode)
		}
		return z, nil
	}
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's download was empty"}
	}
	low := strings.ToLower(string(trimmed[:min(len(trimmed), 64)]))
	if strings.HasPrefix(low, "<!doctype") || strings.HasPrefix(low, "<html") {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site sent a web page instead of a subtitle"}
	}
	return b, nil
}
