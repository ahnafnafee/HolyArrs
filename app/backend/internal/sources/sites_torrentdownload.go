package sources

import (
	"context"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var (
	tdRowRE   = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	tdLinkRE  = regexp.MustCompile(`(?is)<div\s+class=["'][^"']*tt-name[^"']*["'][^>]*>.*?<a\s+href=["'](/([0-9a-f]{40})/[^"']*)["'][^>]*>(.*?)</a>`)
	tdSeedRE  = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*tdseed[^"']*["'][^>]*>\s*([0-9,]+)\s*</td>`)
	tdLeechRE = regexp.MustCompile(`(?is)<td\s+class=["'][^"']*tdleech[^"']*["'][^>]*>\s*([0-9,]+)\s*</td>`)
	tdCellRE  = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	tdTagRE   = regexp.MustCompile(`(?is)<[^>]+>`)
	// tdSizeCell is a cell that holds only a size, so a size written in a
	// release name ("Movie 2GB x264") is never taken for the torrent's size.
	tdSizeCell = regexp.MustCompile(`(?i)^[\d.,]+\s*[KMGT]i?B$`)
	tdAgeRE    = regexp.MustCompile(`(?i)^(\d+)\s+(minute|hour|day|week|month|year)s?\s+ago$`)
)

// TorrentDownload serves search results and recent uploads via HTML tables,
// with each row link carrying the torrent's 40-hex info hash.
func (c *Client) torrentDownloadSearch(ctx context.Context, base, text string, q Query) ([]Item, error) {
	if !q.feed && text == "" {
		return nil, ErrNothingToSearch
	}
	u := base + "/"
	if !q.feed {
		u = base + "/search?q=" + url.QueryEscape(text)
	}
	raw, err := c.send(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseTorrentDownload(raw, base)
}

func parseTorrentDownload(raw []byte, base string) ([]Item, error) {
	now := time.Now().UTC()
	body := string(raw)
	if !strings.Contains(body, "<table") && !strings.Contains(body, "<html") {
		return nil, &Error{Kind: KindBroken, Msg: "TorrentDownload answered with something that is not its torrent list"}
	}
	var out []Item
	for _, rm := range tdRowRE.FindAllStringSubmatch(body, -1) {
		row := rm[1]
		lm := tdLinkRE.FindStringSubmatch(row)
		if len(lm) != 4 {
			continue
		}
		path := lm[1]
		hash := strings.ToLower(lm[2])
		title := strings.TrimSpace(htmlesc.UnescapeString(tdTagRE.ReplaceAllString(lm[3], "")))
		if title == "" || !releasename.ValidInfoHash(hash) || strings.Trim(hash, "0") == "" {
			continue
		}
		var size int64
		var published time.Time
		for _, cm := range tdCellRE.FindAllStringSubmatch(row, -1) {
			if strings.Contains(cm[1], "tt-name") {
				continue
			}
			cell := strings.Join(strings.Fields(cellText(cm[1])), " ")
			if size == 0 && tdSizeCell.MatchString(cell) {
				size = parseSize(cell)
			} else if published.IsZero() {
				published = tdAge(cell, now)
			}
		}
		if size <= 0 {
			continue
		}
		it := Item{
			Title:     title,
			GUID:      hash,
			InfoHash:  hash,
			Protocol:  "torrent",
			Size:      size,
			Link:      "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(title),
			InfoURL:   base + path,
			Published: published,
		}
		if sm := tdSeedRE.FindStringSubmatch(row); len(sm) == 2 {
			seeds, _ := strconv.Atoi(strings.ReplaceAll(sm[1], ",", ""))
			seeds = max(0, seeds)
			leech := 0
			if lcm := tdLeechRE.FindStringSubmatch(row); len(lcm) == 2 {
				leech, _ = strconv.Atoi(strings.ReplaceAll(lcm[1], ",", ""))
				leech = max(0, leech)
			}
			it.Seeders = intPtr(seeds)
			it.Peers = intPtr(seeds + leech)
		}
		out = append(out, it)
	}
	return out, nil
}

// tdAge reads the site's "3 days ago" upload age; zero when the cell is not one.
func tdAge(cell string, now time.Time) time.Time {
	m := tdAgeRE.FindStringSubmatch(cell)
	if m == nil {
		return time.Time{}
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return time.Time{}
	}
	switch strings.ToLower(m[2]) {
	case "minute":
		return now.Add(-time.Duration(n) * time.Minute)
	case "hour":
		return now.Add(-time.Duration(n) * time.Hour)
	case "day":
		return now.AddDate(0, 0, -n)
	case "week":
		return now.AddDate(0, 0, -7*n)
	case "month":
		return now.AddDate(0, -n, 0)
	}
	return now.AddDate(-n, 0, 0)
}
