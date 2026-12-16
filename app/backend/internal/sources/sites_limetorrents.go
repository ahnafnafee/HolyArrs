package sources

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var (
	limeHashRE  = regexp.MustCompile(`(?i)(?:^|[^0-9a-f])([0-9a-f]{40})(?:[^0-9a-f]|$)`)
	limeSeedsRE = regexp.MustCompile(`(?i)Seeds:\s*([\d,]+)`)
	limeLeechRE = regexp.MustCompile(`(?i)Leechers:?\s*([\d,]+)`)
)

// LimeTorrents serves recent uploads and search results via RSS.
func (c *Client) limeTorrentsSearch(ctx context.Context, base, text string, q Query) ([]Item, error) {
	if !q.feed && text == "" {
		return nil, ErrNothingToSearch
	}
	u := base + "/rss/"
	if !q.feed {
		cat := "all"
		switch {
		case q.Music:
			cat = "music"
		case q.TV:
			cat = "tv"
		default:
			cat = "movies"
		}
		u = base + "/searchrss/" + cat + "/" + url.PathEscape(text) + "/"
	}
	raw, err := c.send(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseLimeTorrents(raw)
}

type limeRSS struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title     string `xml:"title"`
		Link      string `xml:"link"`
		PubDate   string `xml:"pubDate"`
		Size      string `xml:"size"`
		Desc      string `xml:"description"`
		Enclosure struct {
			URL    string `xml:"url,attr"`
			Length string `xml:"length,attr"`
		} `xml:"enclosure"`
	} `xml:"channel>item"`
}

func parseLimeTorrents(raw []byte) ([]Item, error) {
	var feed limeRSS
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "LimeTorrents answered with something that is not its RSS feed"}
	}
	var out []Item
	for _, row := range feed.Items {
		title := strings.TrimSpace(row.Title)
		if title == "" {
			continue
		}
		m := limeHashRE.FindStringSubmatch(row.Enclosure.URL)
		if len(m) < 2 {
			continue
		}
		hash := strings.ToLower(m[1])
		if !releasename.ValidInfoHash(hash) || strings.Trim(hash, "0") == "" {
			continue
		}
		size, err := strconv.ParseInt(strings.TrimSpace(row.Size), 10, 64)
		if err != nil || size <= 0 {
			size = parseSize(row.Size)
		}
		if size <= 0 {
			size, _ = strconv.ParseInt(strings.TrimSpace(row.Enclosure.Length), 10, 64)
		}
		if size <= 0 {
			continue
		}
		it := Item{
			Title:    title,
			GUID:     hash,
			InfoHash: hash,
			Protocol: "torrent",
			Size:     size,
			Link:     "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(title),
			InfoURL:  webLink(row.Link),
		}
		if sm := limeSeedsRE.FindStringSubmatch(row.Desc); len(sm) == 2 {
			seeds, _ := strconv.Atoi(strings.ReplaceAll(sm[1], ",", ""))
			seeds = max(0, seeds)
			leech := 0
			if lm := limeLeechRE.FindStringSubmatch(row.Desc); len(lm) == 2 {
				leech, _ = strconv.Atoi(strings.ReplaceAll(lm[1], ",", ""))
				leech = max(0, leech)
			}
			it.Seeders = intPtr(seeds)
			it.Peers = intPtr(seeds + leech)
		}
		if t, err := parseRSSDate(row.PubDate); err == nil {
			it.Published = t
		}
		out = append(out, it)
	}
	return out, nil
}

func parseRSSDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errBadDate
}

var errBadDate = xml.UnmarshalError("bad date")
