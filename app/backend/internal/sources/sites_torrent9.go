package sources

import (
	"context"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	t9RowRE  = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	t9CellRE = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	t9HrefRE = regexp.MustCompile(`(?is)<a\s+[^>]*href=["'](/[^"']+)["'][^>]*>(.*?)</a>`)
)

// Torrent9 serves French-language movie and show listings in HTML tables; the
// magnet link is resolved lazily at grab time via GrabLink.
func (c *Client) torrent9Search(ctx context.Context, base, text string, q Query) ([]Item, error) {
	if q.Music {
		return nil, nil
	}
	u := base + "/home/"
	if !q.feed && text != "" {
		u = base + "/search_torrent/" + url.PathEscape(text)
	}
	raw, err := c.send(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseTorrent9(raw, base)
}

func parseTorrent9(raw []byte, base string) ([]Item, error) {
	body := string(raw)
	if !strings.Contains(body, "<table") && !strings.Contains(body, "<html") {
		return nil, &Error{Kind: KindBroken, Msg: "Torrent9 answered with something that is not its torrent list"}
	}
	var out []Item
	for _, rm := range t9RowRE.FindAllStringSubmatch(body, -1) {
		cells := t9CellRE.FindAllStringSubmatch(rm[1], -1)
		if len(cells) < 4 {
			continue
		}
		lm := t9HrefRE.FindStringSubmatch(cells[0][1])
		if len(lm) != 3 {
			continue
		}
		path := lm[1]
		title := strings.TrimSpace(htmlesc.UnescapeString(x1337TagRE.ReplaceAllString(lm[2], "")))
		if title == "" {
			continue
		}
		sizeText := strings.TrimSpace(htmlesc.UnescapeString(x1337TagRE.ReplaceAllString(cells[1][1], "")))
		// Torrent9 uses French "Go"/"Mo"/"Ko" alongside GB/MB/KB.
		sizeText = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(sizeText, "Go", "GB"), "Mo", "MB"), "Ko", "KB")
		size := parse1337Size(sizeText)
		if size <= 0 {
			continue
		}
		link := base + path
		seeds := max(0, t9Count(cells[2][1]))
		leech := max(0, t9Count(cells[3][1]))
		out = append(out, Item{
			Title:    title,
			GUID:     link,
			Protocol: "torrent",
			Size:     size,
			Link:     link,
			InfoURL:  link,
			Seeders:  intPtr(seeds),
			Peers:    intPtr(seeds + leech),
		})
	}
	return out, nil
}

// t9Count reads a seeders or leechers cell; large counts carry thousands
// separators ("1,234", "1 234").
func t9Count(cell string) int {
	text := strings.TrimSpace(htmlesc.UnescapeString(x1337TagRE.ReplaceAllString(cell, "")))
	text = strings.NewReplacer(",", "", ".", "", " ", "", "\u00a0", "").Replace(text)
	n, _ := strconv.Atoi(text)
	return n
}
