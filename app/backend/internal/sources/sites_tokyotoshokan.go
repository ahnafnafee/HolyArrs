package sources

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var (
	ttHashRE = regexp.MustCompile(`(?i)btih:([0-9a-f]{40})`)
	ttSizeRE = regexp.MustCompile(`(?i)Size:\s*([\d.,]+[\s\x{a0}]*[KMGT]i?B)`)
	// ttEither is Nyaa's "(05|5)" either-number form, which Tokyo Toshokan
	// does not know: it would look for the brackets and bar as words.
	ttEither   = regexp.MustCompile(`\((\d{2})\|\d\)$`)
	ttSeedsRE  = regexp.MustCompile(`(?i)Seeders:\s*([\d,]+)`)
	ttLeechRE  = regexp.MustCompile(`(?i)Leechers:\s*([\d,]+)`)
	ttMagnetRE = regexp.MustCompile(`magnet:\?xt=urn:btih:[^\s"<]+`)
)

// Tokyo Toshokan serves anime torrents via its RSS feed (?rss=1).
func (c *Client) tokyoToshokanSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if q.Music {
		return nil, nil
	}
	v := url.Values{"rss": {"1"}, "cat": {"1"}}
	if !q.feed {
		text := ttEither.ReplaceAllString(nyaaText(q), "$1")
		if text == "" {
			return nil, ErrNothingToSearch
		}
		v.Set("terms", text)
	}
	raw, err := c.send(ctx, http.MethodGet, base+"/?"+v.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	return parseTokyoToshokan(raw)
}

type ttRSS struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title     string `xml:"title"`
		Link      string `xml:"link"`
		GUID      string `xml:"guid"`
		PubDate   string `xml:"pubDate"`
		Desc      string `xml:"description"`
		Enclosure struct {
			URL    string `xml:"url,attr"`
			Length int64  `xml:"length,attr"`
		} `xml:"enclosure"`
	} `xml:"channel>item"`
}

func parseTokyoToshokan(raw []byte) ([]Item, error) {
	var feed ttRSS
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "Tokyo Toshokan answered with something that is not its RSS feed"}
	}
	var out []Item
	for _, row := range feed.Items {
		title := strings.TrimSpace(row.Title)
		if title == "" {
			continue
		}
		var hash string
		if hm := ttHashRE.FindStringSubmatch(row.Desc); len(hm) == 2 {
			hash = strings.ToLower(hm[1])
		}
		if !releasename.ValidInfoHash(hash) || strings.Trim(hash, "0") == "" {
			continue
		}
		size := row.Enclosure.Length
		if size <= 0 {
			size = parseHumanSize(row.Desc)
		}
		if size <= 0 {
			continue
		}
		link := webLink(row.Enclosure.URL)
		if link == "" {
			if mm := ttMagnetRE.FindString(row.Desc); mm != "" {
				link = mm
			} else {
				link = "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(title)
			}
		}
		it := Item{
			Title:    title,
			GUID:     hash,
			InfoHash: hash,
			Protocol: "torrent",
			Size:     size,
			Link:     link,
			InfoURL:  webLink(row.GUID),
		}
		if it.InfoURL == "" {
			it.InfoURL = webLink(row.Link)
		}
		if sm := ttSeedsRE.FindStringSubmatch(row.Desc); len(sm) == 2 {
			seeds, _ := strconv.Atoi(strings.ReplaceAll(sm[1], ",", ""))
			seeds = max(0, seeds)
			leech := 0
			if lm := ttLeechRE.FindStringSubmatch(row.Desc); len(lm) == 2 {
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

func parseHumanSize(text string) int64 {
	if m := ttSizeRE.FindStringSubmatch(text); m != nil {
		return parseSize(m[1])
	}
	return 0
}
