package downloads

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// announceSeen is the last answer of trackerWorks for one torrent.
type announceSeen struct {
	works bool
	at    time.Time
}

const (
	// announceKeep is how long one answer is reused. qBittorrent announces every 30 minutes or so, so a few minutes is fresh enough.
	announceKeep = 5 * time.Minute
	// announceChecks caps the tracker lookups one list makes, so a client with many public torrents stays quick. The rest are checked on later lists.
	announceChecks = 20
	// announceForget drops answers for torrents not seen flagged for this long (removed, or fixed).
	announceForget = 30 * time.Minute
)

// settleAnnounce clears the announce problem on torrents that qBittorrent flags because one announce address
// failed (it sets has_other_announce_error when any address failed, not when all did) while a real tracker
// still works. A torrent not checked yet, or whose trackers cannot be read, keeps the problem. An old answer is
// used until its torrent's turn to be checked again comes, so nothing flickers when many expire together.
func (q *Qbittorrent) settleAnnounce(ctx context.Context, ts []qbitTorrent, out []Job) {
	now, checks := time.Now(), 0
	q.annMu.Lock()
	for h, s := range q.ann {
		if now.Sub(s.at) > announceForget {
			delete(q.ann, h)
		}
	}
	q.annMu.Unlock()
	for i, t := range ts {
		if !t.OtherErr || out[i].TrackerProblem != "announce" {
			continue
		}
		h := strings.ToLower(t.Hash)
		q.annMu.Lock()
		s, ok := q.ann[h]
		q.annMu.Unlock()
		if (!ok || now.Sub(s.at) > announceKeep) && checks < announceChecks {
			checks++
			if works, err := q.trackerWorks(ctx, h); err == nil {
				s = announceSeen{works: works, at: now}
				q.annMu.Lock()
				if q.ann == nil {
					q.ann = map[string]announceSeen{}
				}
				q.ann[h] = s
				q.annMu.Unlock()
			}
		}
		if s.works {
			out[i].TrackerProblem = ""
		}
	}
}

// trackerWorks reports whether any real tracker of a torrent is Working. DHT, PeX and LSD (negative tier) do not count.
func (q *Qbittorrent) trackerWorks(ctx context.Context, h string) (bool, error) {
	b, err := q.call(ctx, http.MethodGet, "torrents/trackers", url.Values{"hash": {h}})
	if err != nil {
		return false, err
	}
	var rows []struct {
		Tier   int `json:"tier"`
		Status int `json:"status"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.Tier >= 0 && r.Status == 2 {
			return true, nil
		}
	}
	return false, nil
}
