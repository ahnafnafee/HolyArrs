package sites

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// soustitreseu reads sous-titres.eu, a French site with French and some
// English subtitles for shows and movies, no account. Its search page links
// each title's own page; that page lists every zip with its language flags,
// the episode it covers (one episode, a season, or a range such as 401@406)
// and the team. Season and range zips hold one file per episode, so Download
// keeps only the asked episode, in the asked language when the zip has both.
type soustitreseu struct {
	c *client

	mu    sync.Mutex
	pages map[string]string // kind, folded title and year -> title page path
}

// stMinGap keeps the site's load gentle whatever the site row says.
var stMinGap = 2 * time.Second

func newSousTitresEU(c *client) *soustitreseu {
	c.keyHeader = ""
	c.userAgent = browserAgent
	if g := int(stMinGap / time.Millisecond); c.cfg.GapMS < g {
		c.cfg.GapMS = g
	}
	return &soustitreseu{c: c, pages: map[string]string{}}
}

var (
	stTitlePage = regexp.MustCompile(`^/(series|films)/([a-z0-9_-]{1,120})\.html$`)
	stZip       = regexp.MustCompile(`^/(series|films)/download/([a-z0-9]{6,32})/([^/]{1,200}\.zip)$`)
	stNameYear  = regexp.MustCompile(`^(.*?)\s*\(\s*([0-9]{4})\s*\)`)
	stSaison    = regexp.MustCompile(`^saison-([0-9]{1,3})$`)
	stOneEp     = regexp.MustCompile(`^([0-9]{1,3})\s*[x×]\s*([0-9]{1,4})$`)
	stPack      = regexp.MustCompile(`^S\s*([0-9]{1,3})$`)
	stRange     = regexp.MustCompile(`(?:^|[^0-9])([0-9]{1,2})([0-9]{2})@([0-9]{1,2})([0-9]{2})(?:[^0-9]|$)`)
	stLangFR    = regexp.MustCompile(`(?i)(?:^|[^a-z])(fr|fre|fra|french|vf|vff|vostfr)(?:[^a-z]|$)`)
	stLangEN    = regexp.MustCompile(`(?i)(?:^|[^a-z])(en|eng|english|vo|vost)(?:[^a-z]|$)`)
)

// stFlags maps the site's flag alt text to our codes; it has only these two.
var stFlags = map[string]string{"fr": "fr", "en": "en"}

type stRow struct {
	link, file, num, team string
	langs                 []string
	season                int // from the season block the row sits in; 0 on a movie page
}

// covers says whether a row on a show page is for the episode.
func (r stRow) covers(season, episode int) bool {
	num := strings.TrimSpace(strings.ReplaceAll(r.num, " ", " "))
	if m := stRange.FindStringSubmatch(r.file); m != nil {
		s1, _ := strconv.Atoi(m[1])
		e1, _ := strconv.Atoi(m[2])
		s2, _ := strconv.Atoi(m[3])
		e2, _ := strconv.Atoi(m[4])
		return s1 == season && s2 == season && episode >= e1 && episode <= e2
	}
	if m := stOneEp.FindStringSubmatch(num); m != nil {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		return s == season && e == episode
	}
	if m := stPack.FindStringSubmatch(num); m != nil {
		s, _ := strconv.Atoi(m[1])
		return s == season
	}
	if s, e, ok := tlWho(r.file); ok {
		return s == season && (e == 0 || e == episode)
	}
	return r.season == season
}

func (s *soustitreseu) Search(ctx context.Context, q Query) ([]Candidate, error) {
	kind := ""
	switch {
	case q.Kind == "movie":
		kind = "films"
	case q.Kind == "episode" && q.Season > 0 && q.Episode > 0:
		kind = "series"
	}
	if kind == "" || strings.TrimSpace(q.Title) == "" {
		return nil, nil
	}
	var langs []string
	for _, l := range wantedLangs(q.Languages) {
		if l == "fr" || l == "en" {
			langs = append(langs, l)
		}
	}
	if len(langs) == 0 {
		return nil, nil
	}
	page, err := s.titlePage(ctx, kind, q.Title, q.Year)
	if err != nil || page == "" {
		return nil, err
	}
	b, err := s.c.getPage(ctx, page, nil, true)
	if err != nil || b == nil {
		return nil, err
	}
	var out []Candidate
	for _, r := range s.rows(b, kind) {
		if kind == "series" && !r.covers(q.Season, q.Episode) {
			continue
		}
		release := strings.TrimSuffix(r.file, ".zip")
		for _, l := range r.langs {
			if !langWanted(langs, l) || len(out) >= addic7edMaxRows {
				continue
			}
			c := Candidate{Site: s.c.cfg.Name, Key: r.link + "#" + l, Language: l, Title: q.Title, Year: q.Year, Uploader: clip(r.team),
				Format: "srt", Link: r.link}
			if kind == "series" {
				c.Season, c.Episode = q.Season, q.Episode
			}
			if release != "" {
				c.ReleaseNames = []string{clip(release)}
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// titlePage finds the title's own page through the search page. A title the
// site does not have is not kept, so one it adds later is found.
func (s *soustitreseu) titlePage(ctx context.Context, kind, title string, year int) (string, error) {
	key := kind + "|" + fold(title) + "|" + strconv.Itoa(year)
	s.mu.Lock()
	p, ok := s.pages[key]
	s.mu.Unlock()
	if ok {
		return p, nil
	}
	b, err := s.c.getPage(ctx, "/search.html?q="+url.QueryEscape(title), nil, true)
	if err != nil || b == nil {
		return "", err
	}
	best, bestOff := "", 99
	for _, l := range links(b) {
		lp, ok := sitePath(s.c, l.href)
		if !ok {
			continue
		}
		m := stTitlePage.FindStringSubmatch(lp)
		if m == nil || m[1] != kind {
			continue
		}
		name, y := l.text, 0
		if ny := stNameYear.FindStringSubmatch(name); ny != nil {
			name = ny[1]
			y, _ = strconv.Atoi(ny[2])
		}
		if !sameName(name, title) {
			continue
		}
		// The site's movie years are sometimes a year off the real release.
		off := 0
		if year > 0 && y > 0 {
			off = max(y-year, year-y)
		}
		if off > 1 {
			continue
		}
		if off < bestOff {
			best, bestOff = lp, off
		}
	}
	if best == "" {
		return "", nil
	}
	s.mu.Lock()
	if len(s.pages) > 1000 {
		s.pages = map[string]string{}
	}
	s.pages[key] = best
	s.mu.Unlock()
	return best, nil
}

// rows reads every zip link on a title page. Links are relative to the page
// (download/<id>/<file>.zip), so they are joined under its kind.
func (s *soustitreseu) rows(b []byte, kind string) []stRow {
	var out []stRow
	var cur *stRow
	var capture *strings.Builder
	var into *string
	season := 0
	tokens(b, func(t token) {
		switch {
		case t.tag == "div" && !t.end:
			if m := stSaison.FindStringSubmatch(attr(t.attrs, "id")); m != nil {
				season, _ = strconv.Atoi(m[1])
			}
		case t.tag == "a" && !t.end:
			cur = nil
			href := strings.TrimSpace(t.href)
			if strings.HasPrefix(href, "download/") {
				href = "/" + kind + "/" + href
			}
			p, ok := sitePath(s.c, href)
			if !ok {
				return
			}
			if u, err := url.PathUnescape(p); err == nil {
				p = u
			}
			if m := stZip.FindStringSubmatch(p); m != nil && m[1] == kind {
				cur = &stRow{link: p, file: m[3], season: season}
			}
		case t.tag == "a" && t.end:
			if cur != nil && len(cur.langs) > 0 && len(out) < addic7edMaxRows {
				out = append(out, *cur)
			}
			cur, capture, into = nil, nil, nil
		case cur == nil:
		case t.tag == "img" && !t.end:
			if l := stFlags[strings.ToLower(strings.TrimSpace(attr(t.attrs, "alt")))]; l != "" && !langWanted(cur.langs, l) {
				cur.langs = append(cur.langs, l)
			}
		case t.tag == "span" && !t.end && hasClass(t.attrs, "episodenum"):
			capture, into = &strings.Builder{}, &cur.num
		case t.tag == "span" && !t.end && hasClass(t.attrs, "team"):
			capture, into = &strings.Builder{}, &cur.team
		case t.tag == "span" && t.end && capture != nil:
			*into = clip(capture.String())
			capture, into = nil, nil
		case t.tag == "" && capture != nil && capture.Len() < extraMaxText:
			capture.WriteString(t.text)
		}
	})
	return out
}

// stKey splits a candidate key into its zip path and language.
func stKey(key string) (string, string, bool) {
	p, lang, ok := strings.Cut(key, "#")
	if !ok || stFlags[lang] == "" || !stZip.MatchString(p) || strings.Contains(p, "..") {
		return "", "", false
	}
	return p, lang, true
}

func (s *soustitreseu) Download(ctx context.Context, c Candidate) ([]byte, error) {
	p, lang, ok := stKey(c.Key)
	if !ok {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site sent a link HolyArrs cannot follow"}
	}
	m := stZip.FindStringSubmatch(p)
	raw, err := s.c.ref("/" + m[1] + "/download/" + m[2] + "/" + url.PathEscape(m[3]))
	if err != nil {
		return nil, err
	}
	b, err := s.c.do(ctx, http.MethodGet, raw, nil, nil, "", maxDownloadBody, false)
	if err != nil {
		return nil, err
	}
	z, err := tlAsZip(b)
	if err != nil {
		return nil, err
	}
	return stPick(z, c.Season, c.Episode, lang)
}

// stPick keeps the one subtitle for the episode (0 on a movie) and language.
// A zip with one subtitle is sent as it is. Files that name no language are
// kept when none names the asked one, since most zips here are French only.
func stPick(z []byte, season, episode int, lang string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's download is not a zip"}
	}
	var subs []*zip.File
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() && tlSubExt[strings.ToLower(path.Ext(f.Name))] {
			subs = append(subs, f)
		}
	}
	if len(subs) > tlMaxFiles {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's zip holds too many files"}
	}
	if len(subs) == 0 {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's zip holds no subtitle"}
	}
	if len(subs) == 1 {
		return z, nil
	}
	base := func(f *zip.File) string { return path.Base(strings.ReplaceAll(f.Name, `\`, "/")) }
	if episode > 0 {
		var eps []*zip.File
		for _, f := range subs {
			if sn, ep, ok := tlWho(base(f)); ok && ep == episode && (season <= 0 || sn == season) {
				eps = append(eps, f)
			}
		}
		if len(eps) == 0 {
			return nil, &Error{Kind: KindUnreadable, Msg: "the zip holds no file for this episode"}
		}
		subs = eps
	}
	if len(subs) > 1 {
		mine, other := stLangFR, stLangEN
		if lang == "en" {
			mine, other = stLangEN, stLangFR
		}
		var named, plain []*zip.File
		for _, f := range subs {
			n := strings.TrimSuffix(base(f), path.Ext(base(f)))
			switch {
			case mine.MatchString(n) && !other.MatchString(n):
				named = append(named, f)
			case !mine.MatchString(n) && !other.MatchString(n):
				plain = append(plain, f)
			}
		}
		switch {
		case len(named) > 0:
			subs = named
		case len(plain) > 0:
			subs = plain
		default:
			return nil, &Error{Kind: KindUnreadable, Msg: "the zip holds no file in this language"}
		}
	}
	// Several files still left (parts of one movie, or copies for different
	// cuts): the first in the zip, as the site lists them.
	hit := subs[0]
	if hit.UncompressedSize64 > tlMaxEntry {
		return nil, &Error{Kind: KindUnreadable, Msg: "the subtitle in the zip is too big"}
	}
	rc, err := hit.Open()
	if err != nil {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's zip could not be read"}
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, tlMaxEntry+1))
	if err != nil || len(data) > tlMaxEntry {
		return nil, &Error{Kind: KindUnreadable, Msg: "the subtitle in the zip is too big"}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(base(hit))
	if err != nil {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's zip could not be read"}
	}
	if _, err := w.Write(data); err != nil || zw.Close() != nil {
		return nil, &Error{Kind: KindUnreadable, Msg: "the site's zip could not be read"}
	}
	return buf.Bytes(), nil
}
