package sources

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SubsPlease answers with its release list as JSON, one entry per episode,
// each with a magnet per resolution.

func parseSubsPlease(raw []byte) ([]Item, error) {
	// An empty search answers with an empty list rather than an object.
	if s := strings.TrimSpace(string(raw)); s == "[]" || s == "" {
		return nil, nil
	}
	var x map[string]struct {
		Release   string `json:"release_date"`
		Show      string `json:"show"`
		Episode   string `json:"episode"`
		Downloads []struct {
			Res    string `json:"res"`
			Magnet string `json:"magnet"`
		} `json:"downloads"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "SubsPlease answered with something that is not its release list"}
	}
	keys := make([]string, 0, len(x))
	for k := range x {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Item
	for _, k := range keys {
		e := x[k]
		var when time.Time
		if t, err := time.Parse(time.RFC1123Z, e.Release); err == nil {
			when = t.UTC()
		}
		for _, d := range e.Downloads {
			m, err := url.Parse(d.Magnet)
			if err != nil || m.Scheme != "magnet" {
				continue
			}
			mq := m.Query()
			name := strings.TrimSpace(mq.Get("dn"))
			if name == "" {
				name = fmt.Sprintf("[SubsPlease] %s - %s (%sp)", e.Show, e.Episode, d.Res)
			}
			it := Item{Title: name, GUID: d.Magnet, Link: d.Magnet, Protocol: "torrent", Published: when}
			it.Size, _ = strconv.ParseInt(mq.Get("xl"), 10, 64)
			if h := magnetHash(mq.Get("xt")); h != "" {
				it.InfoHash = h
			}
			out = append(out, it)
		}
	}
	return out, nil
}
