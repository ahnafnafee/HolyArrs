package sources

import (
	"context"
	htmlesc "html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

var (
	bfgRowRE     = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	bfgDetailsRE = regexp.MustCompile(`(?is)<a\s+[^>]*href=["'](details\.php\?id=[^"']+)["'][^>]*>(.*?)</a>`)
	bfgCellRE    = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	bfgTagRE     = regexp.MustCompile(`(?is)<[^>]+>`)
	bfgSizeRE    = regexp.MustCompile(`(?i)([0-9]+(?:[.,][0-9]+)?)\s*(TiB|GiB|MiB|KiB|TB|GB|MB|KB|B|ТБ|ГБ|МБ|КБ)`)
)

// BigFANGroup serves Russian-language public torrent listings in windows-1251
// HTML via browse.php?ajax=1, rewriting details.php links to download.php.
func (c *Client) bigFanGroupSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	v := url.Values{"ajax": {"1"}}
	if q.feed {
		v.Set("year", "1")
	} else {
		term := textQuery(Query{Title: q.Title})
		if q.Music && term == "" {
			term = strings.TrimSpace(q.Artist + " " + q.Album)
		}
		if term == "" {
			return nil, ErrNothingToSearch
		}
		v.Set("search", term)
		v.Set("cat", "0")
		v.Set("incldead", "1")
		v.Set("year", "0")
		v.Set("format", "0")
		v.Set("s", "added")
		v.Set("d", "desc")
	}
	raw, err := c.send(ctx, http.MethodGet, base+"/browse.php?"+v.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	return parseBigFanGroup(raw, base)
}

func parseBigFanGroup(raw []byte, base string) ([]Item, error) {
	// The site serves windows-1251; a page already in UTF-8 (a mirror or a
	// future change) is kept as it is so its Cyrillic is not garbled.
	if !utf8.Valid(raw) {
		if decoded, err := charmap.Windows1251.NewDecoder().Bytes(raw); err == nil {
			raw = decoded
		}
	}
	body := string(raw)
	if !strings.Contains(body, "<tr") && !strings.Contains(body, "<table") && !strings.Contains(body, "<html") {
		return nil, &Error{Kind: KindBroken, Msg: "BigFANGroup answered with something that is not its torrent list"}
	}
	var out []Item
	for _, rm := range bfgRowRE.FindAllStringSubmatch(body, -1) {
		row := rm[1]
		if !strings.Contains(row, "browse.php?cat=") {
			continue
		}
		dm := bfgDetailsRE.FindStringSubmatch(row)
		if len(dm) != 3 {
			continue
		}
		details := strings.TrimSpace(htmlesc.UnescapeString(dm[1]))
		title := strings.TrimSpace(htmlesc.UnescapeString(bfgTagRE.ReplaceAllString(dm[2], "")))
		if title == "" {
			continue
		}
		cells := bfgCellRE.FindAllStringSubmatch(row, -1)
		if len(cells) < 8 {
			continue
		}
		sizeText := strings.TrimSpace(htmlesc.UnescapeString(bfgTagRE.ReplaceAllString(cells[5][1], "")))
		size := parseBFGSize(sizeText)
		if size <= 0 {
			continue
		}
		seeds := max(0, t9Count(cells[6][1]))
		leech := max(0, t9Count(cells[7][1]))
		dlPath := strings.Replace(details, "details.php", "download.php", 1)
		out = append(out, Item{
			Title:    title,
			GUID:     base + "/" + details,
			Protocol: "torrent",
			Size:     size,
			Link:     base + "/" + dlPath,
			InfoURL:  base + "/" + details,
			Seeders:  intPtr(seeds),
			Peers:    intPtr(seeds + leech),
		})
	}
	return out, nil
}

func parseBFGSize(raw string) int64 {
	m := bfgSizeRE.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return 0
	}
	numStr := strings.ReplaceAll(m[1], ",", ".")
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val <= 0 {
		return 0
	}
	var mult float64 = 1
	switch strings.ToUpper(m[2]) {
	case "KIB":
		mult = 1024
	case "MIB":
		mult = 1024 * 1024
	case "GIB":
		mult = 1024 * 1024 * 1024
	case "TIB":
		mult = 1024 * 1024 * 1024 * 1024
	case "KB", "КБ":
		mult = 1000
	case "MB", "МБ":
		mult = 1000 * 1000
	case "GB", "ГБ":
		mult = 1000 * 1000 * 1000
	case "TB", "ТБ":
		mult = 1000 * 1000 * 1000 * 1000
	}
	return int64(val * mult)
}
