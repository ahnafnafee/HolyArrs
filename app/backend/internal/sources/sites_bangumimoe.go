package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// bangumiEither is Nyaa's "(05|5)" either-number form, which Bangumi Moe's
// search does not know.
var bangumiEither = regexp.MustCompile(`\((\d{2})\|\d\)$`)

// Bangumi Moe serves anime torrents through its JSON API.
func (c *Client) bangumiMoeSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if q.Music {
		return nil, nil
	}
	var (
		raw []byte
		err error
	)
	if q.feed {
		raw, err = c.send(ctx, http.MethodGet, base+"/api/torrent/page/1", nil, nil)
	} else {
		text := bangumiEither.ReplaceAllString(nyaaText(q), "$1")
		if text == "" {
			return nil, ErrNothingToSearch
		}
		payload, _ := json.Marshal(map[string]string{"query": text})
		raw, err = c.send(ctx, http.MethodPost, base+"/api/v2/torrent/search", payload, http.Header{"Content-Type": {"application/json"}})
	}
	if err != nil {
		return nil, err
	}
	return parseBangumiMoe(raw, base)
}

type bangumiResponse struct {
	Torrents []struct {
		ID          string `json:"_id"`
		Title       string `json:"title"`
		InfoHash    string `json:"infoHash"`
		Magnet      string `json:"magnet"`
		Size        string `json:"size"`
		PublishTime string `json:"publish_time"`
		Seeders     *int   `json:"seeders"`
		Leechers    *int   `json:"leechers"`
	} `json:"torrents"`
}

func parseBangumiMoe(raw []byte, base string) ([]Item, error) {
	var resp bangumiResponse
	if err := json.Unmarshal(raw, &resp); err != nil || resp.Torrents == nil {
		return nil, &Error{Kind: KindBroken, Msg: "Bangumi Moe answered with something that is not its torrent list"}
	}
	var out []Item
	for _, row := range resp.Torrents {
		title := strings.TrimSpace(row.Title)
		hash := strings.ToLower(strings.TrimSpace(row.InfoHash))
		if title == "" || !releasename.ValidInfoHash(hash) || strings.Trim(hash, "0") == "" {
			continue
		}
		size := parseSize(row.Size)
		if size <= 0 {
			continue
		}
		link := strings.TrimSpace(row.Magnet)
		if !strings.HasPrefix(link, "magnet:") {
			link = "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(title)
		}
		it := Item{
			Title:    title,
			GUID:     hash,
			InfoHash: hash,
			Protocol: "torrent",
			Size:     size,
			Link:     link,
		}
		if id := strings.TrimSpace(row.ID); id != "" {
			it.InfoURL = base + "/torrent/" + url.PathEscape(id)
		}
		if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(row.PublishTime)); err == nil {
			it.Published = t.UTC()
		}
		if row.Seeders != nil {
			seeds, leech := max(0, *row.Seeders), 0
			if row.Leechers != nil {
				leech = max(0, *row.Leechers)
			}
			it.Seeders, it.Peers = intPtr(seeds), intPtr(seeds+leech)
		}
		out = append(out, it)
	}
	return out, nil
}
