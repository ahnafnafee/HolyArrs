package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// The Pirate Bay exposes its catalogue and recent uploads as JSON via apibay.org.
func (c *Client) tpbSearch(ctx context.Context, base, text string, q Query) ([]Item, error) {
	if !q.feed && text == "" {
		return nil, ErrNothingToSearch
	}
	if q.feed {
		raw, err := c.send(ctx, http.MethodGet, base+"/precompiled/data_top100_recent.json", nil, nil)
		if err != nil {
			return nil, err
		}
		return parseTPB(raw, q.feed)
	}
	imdb := ""
	if !q.TV && !q.Music {
		imdb = fullIMDb(q.IMDb)
	}
	if imdb != "" {
		items, err := c.tpbQuery(ctx, base, imdb, q)
		if err != nil || len(items) > 0 {
			return items, err
		}
		// Many uploads carry no IMDb tag, so an empty ID search falls back to the title.
	}
	items, err := c.tpbQuery(ctx, base, text, q)
	if imdb != "" {
		// Drop titled uploads tagged with a different movie.
		wanted := strings.TrimLeft(strings.TrimPrefix(imdb, "tt"), "0")
		kept := items[:0]
		for _, it := range items {
			if it.IMDb == "" || it.IMDb == wanted {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	return items, err
}

func (c *Client) tpbQuery(ctx context.Context, base, term string, q Query) ([]Item, error) {
	v := url.Values{"q": {term}, "cat": {tpbCategory(q)}}
	raw, err := c.send(ctx, http.MethodGet, base+"/q.php?"+v.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	return parseTPB(raw, false)
}

func tpbCategory(q Query) string {
	switch {
	case q.Music:
		return "100"
	case q.TV:
		return "205,208,212"
	default:
		return "200"
	}
}

type tpbRow struct {
	ID       tpbText `json:"id"`
	Name     string  `json:"name"`
	InfoHash string  `json:"info_hash"`
	Leechers tpbText `json:"leechers"`
	Seeders  tpbText `json:"seeders"`
	Size     tpbText `json:"size"`
	Added    tpbText `json:"added"`
	Category tpbText `json:"category"`
	IMDb     string  `json:"imdb"`
}

// tpbText takes a field the API sends as a string or as a bare number.
type tpbText string

func (t *tpbText) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil {
		s = strings.Trim(string(b), `"`)
		if s == "null" {
			s = ""
		}
	}
	*t = tpbText(s)
	return nil
}

func parseTPB(raw []byte, feedOnly bool) ([]Item, error) {
	var rows []tpbRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "The Pirate Bay answered with something that is not its torrent list"}
	}
	var out []Item
	for _, r := range rows {
		id := strings.TrimSpace(string(r.ID))
		name := strings.TrimSpace(r.Name)
		if id == "" || id == "0" || name == "" || strings.EqualFold(name, "No results returned") {
			continue
		}
		if feedOnly && !tpbMediaCategory(string(r.Category)) {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(r.InfoHash))
		if !releasename.ValidInfoHash(hash) || strings.Trim(hash, "0") == "" {
			continue
		}
		size, err := strconv.ParseInt(strings.TrimSpace(string(r.Size)), 10, 64)
		if err != nil || size <= 0 {
			continue
		}
		seeds, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(string(r.Seeders)), ",", ""))
		leech, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(string(r.Leechers)), ",", ""))
		seeds = max(0, seeds)
		leech = max(0, leech)
		it := Item{
			Title:    name,
			GUID:     hash,
			InfoHash: hash,
			Protocol: "torrent",
			Size:     size,
			Link:     "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(name),
			InfoURL:  "https://thepiratebay.org/description.php?id=" + url.PathEscape(id),
			Seeders:  intPtr(seeds),
			Peers:    intPtr(seeds + leech),
			IMDb:     strings.TrimLeft(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.IMDb)), "tt"), "0"),
		}
		if added, err := strconv.ParseInt(strings.TrimSpace(string(r.Added)), 10, 64); err == nil && added > 0 {
			it.Published = time.Unix(added, 0).UTC()
		}
		out = append(out, it)
	}
	return out, nil
}

// tpbMediaCategory keeps Audio (1xx) and Video (2xx) categories on the newest list.
func tpbMediaCategory(cat string) bool {
	c, err := strconv.Atoi(strings.TrimSpace(cat))
	if err != nil {
		return true
	}
	return (c >= 100 && c < 200) || (c >= 200 && c < 300)
}
