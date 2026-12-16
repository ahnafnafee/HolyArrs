package sources

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Nyaa is read through its site card. Its episode wording and the short
// memory of its answers are here.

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

// keepAnswer remembers what the site answered to the search at address u.
func (c *Client) keepAnswer(u string, items []Item) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.nyaaRecent == nil {
		c.nyaaRecent = map[string]nyaaAnswer{}
	}
	for k, a := range c.nyaaRecent {
		if time.Since(a.at) >= nyaaRepeat {
			delete(c.nyaaRecent, k)
		}
	}
	c.nyaaRecent[u] = nyaaAnswer{at: time.Now(), items: slices.Clone(items)}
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

// answerAgain gives the answer of the same search sent within nyaaRepeat.
func (c *Client) answerAgain(u string) ([]Item, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.nyaaRecent[u]; ok && time.Since(a.at) < nyaaRepeat {
		return slices.Clone(a.items), true
	}
	return nil, false
}
