package sources

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Nyaa serves anime torrents through its RSS, which gives each torrent's
// seeders, info hash and size. A search asks the anime categories, best
// seeded first; the plain list is the newest uploads.

// nyaaAnime is Nyaa's anime category, with all its sub-categories;
// nyaaMusicVideo (anime music videos) is one of them and is left out.
const (
	nyaaAnime      = "1_0"
	nyaaMusicVideo = "1_1"
)

// nyaaTracker is Nyaa's own tracker, put in each magnet so a Downloader
// finds the swarm without the torrent file.
const nyaaTracker = "http://nyaa.tracker.wf:7777/announce"

// nyaaText is what Nyaa is searched with. Anime episodes are named
// "Show - 05" or "Show S2 - 05", not S01E05, so an episode is asked for by
// the title and its number; a season, a daily show or a movie by the title
// alone (a year would hide the many names without one). The second search
// HolyArrs makes for an episode in absolute order already carries the running
// number in its title ("Show 07"). Groups write episodes 1 to 9 as "05" or
// "5", so those ask for both in one call with Nyaa's or ("Show (05|5)").
func nyaaText(q Query) string {
	if q.feed {
		return ""
	}
	t := textQuery(Query{Title: q.Title})
	if !q.TV || t == "" {
		return t
	}
	n := 0
	if q.Episode != "" && !strings.Contains(q.Episode, "/") {
		n, _ = strconv.Atoi(q.Episode)
	} else if end := fmt.Sprintf(" %02d", q.running); q.running > 0 && strings.HasSuffix(t, end) {
		// The running number search: its title ends in the number.
		n, t = q.running, strings.TrimSuffix(t, end)
	}
	switch {
	case n >= 1 && n <= 9:
		return fmt.Sprintf("%s (%02d|%d)", t, n, n)
	case n > 0:
		return fmt.Sprintf("%s %02d", t, n)
	}
	return t
}

// nyaaAddress is the RSS address for a search, or for the newest list.
func nyaaAddress(base string, q Query) string {
	v := url.Values{"page": {"rss"}, "c": {nyaaAnime}, "f": {"0"}}
	if !q.feed {
		v.Set("q", nyaaText(q))
		v.Set("s", "seeders")
		v.Set("o", "desc")
	}
	return base + "/?" + v.Encode()
}

func (c *Client) nyaaSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if q.Music {
		return nil, nil
	}
	if !q.feed && nyaaText(q) == "" {
		return nil, ErrNothingToSearch
	}
	u := nyaaAddress(base, q)
	raw, err := c.send(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	items, err := parseNyaa(raw)
	if err == nil && !q.feed {
		c.mu.Lock()
		if c.nyaaRecent == nil {
			c.nyaaRecent = map[string]nyaaAnswer{}
		}
		for k, a := range c.nyaaRecent {
			if time.Since(a.at) >= nyaaRepeat {
				delete(c.nyaaRecent, k)
			}
		}
		c.nyaaRecent[u] = nyaaAnswer{at: time.Now(), items: slices.Clone(items)}
		c.mu.Unlock()
	}
	return items, err
}

// nyaaRepeat is how long Nyaa's answer to a search is used again for the
// same words. An episode in absolute order is searched by its number in the
// season, then under the other names, then by its running number; in the
// first season two of those are often the same words.
const nyaaRepeat = 2 * time.Minute

// nyaaAnswer is what Nyaa answered to one search.
type nyaaAnswer struct {
	at    time.Time
	items []Item
}

// nyaaAgain gives the answer of the same search sent within nyaaRepeat.
func (c *Client) nyaaAgain(u string) ([]Item, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.nyaaRecent[u]; ok && time.Since(a.at) < nyaaRepeat {
		return slices.Clone(a.items), true
	}
	return nil, false
}

func parseNyaa(raw []byte) ([]Item, error) {
	var x struct {
		XMLName xml.Name `xml:"rss"`
		Items   []struct {
			Title    string `xml:"title"`
			Link     string `xml:"link"`
			GUID     string `xml:"guid"`
			PubDate  string `xml:"pubDate"`
			Seeders  string `xml:"seeders"`
			Leechers string `xml:"leechers"`
			InfoHash string `xml:"infoHash"`
			Category string `xml:"categoryId"`
			Size     string `xml:"size"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(raw, &x); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "Nyaa answered with something that is not its RSS list"}
	}
	out := make([]Item, 0, len(x.Items))
	for _, e := range x.Items {
		name := strings.TrimSpace(e.Title)
		if name == "" || strings.TrimSpace(e.Category) == nyaaMusicVideo {
			continue
		}
		it := Item{Title: name, GUID: strings.TrimSpace(e.GUID), Protocol: "torrent", Size: parseSize(e.Size)}
		if hash := strings.ToLower(strings.TrimSpace(e.InfoHash)); releasename.ValidInfoHash(hash) {
			it.InfoHash = hash
			it.Link = "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(name) + "&tr=" + url.QueryEscape(nyaaTracker)
		} else {
			it.Link = webLink(e.Link)
		}
		if it.Link == "" {
			continue
		}
		if it.GUID == "" {
			it.GUID = it.Link
		}
		it.InfoURL = webLink(e.GUID)
		if s, err := strconv.Atoi(strings.TrimSpace(e.Seeders)); err == nil {
			l, _ := strconv.Atoi(strings.TrimSpace(e.Leechers))
			it.Seeders, it.Peers = intPtr(s), intPtr(s+l)
		}
		if t, err := time.Parse(time.RFC1123Z, strings.TrimSpace(e.PubDate)); err == nil {
			it.Published = t.UTC()
		}
		out = append(out, it)
	}
	return out, nil
}
