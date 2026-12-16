package sources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// The Indexers tab shows each built-in site as the indexers website does:
// a one-line description, its languages and whether it answered the site's
// last check. Carded sites carry their own words; the sites written into the
// app use the website's lines.

// SiteFacts is what the Indexers tab shows beside a built-in site.
type SiteFacts struct {
	About     string   `json:"about"`
	Languages []string `json:"languages"`
}

var builtinFacts = map[string]SiteFacts{
	"unit3d":          {"Any tracker that runs UNIT3D, read with your own API token there.", []string{}},
	"iptorrents":      {"A large private tracker. You sign in with your own account.", []string{"en"}},
	"thepiratebay":    {"The oldest big public torrent index, searched through its own API.", []string{"en"}},
	"limetorrents":    {"A public torrent index with verified uploads and health scores.", []string{"en"}},
	"tokyotoshokan":   {"A long-running public index of Japanese releases and fansubs.", []string{"ja", "en"}},
	"bangumimoe":      {"Anime releases from Chinese and Japanese groups, tagged by show.", []string{"zh", "ja"}},
	"torrentdownload": {"A public torrent search that gathers results from many sites.", []string{"en"}},
	"1337x":           {"A large public torrent index for films, shows and music.", []string{"en"}},
	"torrent9":        {"A French public torrent site for films and shows.", []string{"fr"}},
	"bigfangroup":     {"A Russian public tracker for films, shows and music.", []string{"ru"}},
}

// siteFacts gives every built-in site's facts, a carded site's from its card.
func siteFacts() map[string]SiteFacts {
	all := cards.Current()
	out := make(map[string]SiteFacts, len(Sites))
	for _, s := range Sites {
		if c := all[s.ID]; c != nil {
			out[s.ID] = SiteFacts{About: c.About, Languages: append([]string{}, c.Languages...)}
		} else if f, ok := builtinFacts[s.ID]; ok {
			out[s.ID] = f
		}
	}
	return out
}

// SiteStatus is one site's answer to the indexers website's check, run there every 6 hours.
type SiteStatus struct {
	OK   bool   `json:"ok"`
	Code int    `json:"code"`
	At   string `json:"at"`
}

// statusURL is the indexers website's public check results, the host the card list comes from.
var statusURL = "https://indexers.holyarrs.com/status.json"

var siteStatusCache struct {
	sync.Mutex
	at   time.Time
	data map[string]SiteStatus
	// busy is open while a read is running, else nil.
	busy chan struct{}
}

// siteStatusWait is how long a request waits for the very first read.
const siteStatusWait = 2 * time.Second

// siteStatuses gives the website's check results, read at most once an hour in
// the background; on a failed read it keeps the last good copy, or gives nothing.
func siteStatuses(ctx context.Context) map[string]SiteStatus {
	c := &siteStatusCache
	c.Lock()
	if statusURL != "" && c.busy == nil && (c.at.IsZero() || time.Since(c.at) >= time.Hour) {
		c.busy = make(chan struct{})
		// The answer is for everyone, so leaving the page does not cancel it.
		go readSiteStatuses(context.WithoutCancel(ctx), statusURL, c.busy)
	}
	busy, data := c.busy, c.data
	c.Unlock()
	if data != nil || busy == nil {
		return data
	}
	select {
	case <-busy:
	case <-ctx.Done():
	case <-time.After(siteStatusWait):
	}
	c.Lock()
	defer c.Unlock()
	return c.data
}

func readSiteStatuses(ctx context.Context, url string, done chan struct{}) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var out map[string]SiteStatus
	ok := false
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil); err == nil {
		if resp, err := http.DefaultClient.Do(req); err == nil {
			defer resp.Body.Close()
			ok = resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) == nil
		}
	}
	c := &siteStatusCache
	c.Lock()
	defer c.Unlock()
	if ok {
		c.at, c.data = time.Now(), out
	} else {
		c.at = time.Now().Add(-50 * time.Minute) // try again in 10 minutes
	}
	c.busy = nil
	close(done)
}
