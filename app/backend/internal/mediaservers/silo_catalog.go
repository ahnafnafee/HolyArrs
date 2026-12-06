package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Silo's catalog names each movie, show and episode by a content id and
// gives its tmdb, tvdb and imdb ids. Its admin API has no list of what each
// account marked as watched, so watch state comes from the plays Silo
// recorded as completed: a title marked as watched by hand in Silo is not
// seen.

// siloPage is how many entries one Silo list call asks for: its most.
const siloPage = 200

// siloCatalogItem is one movie, show or episode in Silo's catalog.
type siloCatalogItem struct {
	ContentID string `json:"content_id"`
	Type      string `json:"type"`
	ImdbID    string `json:"imdb_id"`
	TmdbID    string `json:"tmdb_id"`
	TvdbID    string `json:"tvdb_id"`
	SeriesID  string `json:"series_id"`
}

// ids are the item's ids as the servers name them (tvdb:1, tmdb:2, imdb:tt3).
func (it siloCatalogItem) ids() []string {
	var out []string
	for _, p := range [][2]string{{"tvdb", it.TvdbID}, {"tmdb", it.TmdbID}, {"imdb", it.ImdbID}} {
		if p[1] != "" {
			out = append(out, p[0]+":"+p[1])
		}
	}
	return out
}

// siloPaged reads every page of a Silo list at path (with its query in q),
// handing each page's raw items to fn.
func (l *Linker) siloPaged(ctx context.Context, m domain.MediaServer, path string, q url.Values, fn func(items json.RawMessage) error) error {
	q.Set("limit", "200")
	cursor := ""
	seen := map[string]bool{}
	for {
		// A server that hands back a cursor it gave before would loop forever.
		if seen[cursor] {
			return errors.New("the server kept listing the same pages")
		}
		seen[cursor] = true
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		b, err := l.do(ctx, m, http.MethodGet, path+"?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		var page struct {
			Items json.RawMessage `json:"items"`
			Page  *struct {
				NextCursor string `json:"next_cursor"`
				HasMore    bool   `json:"has_more"`
			} `json:"page"`
		}
		if json.Unmarshal(b, &page) != nil || len(page.Items) == 0 || page.Items[0] != '[' {
			return errors.New("the server's answer was not a list")
		}
		if err := fn(page.Items); err != nil {
			return err
		}
		if page.Page == nil || !page.Page.HasMore || page.Page.NextCursor == "" {
			return nil
		}
		cursor = page.Page.NextCursor
	}
}

// siloWalk reads every movie or series (typ) in Silo's catalog, or in one of
// its libraries (library; "" for all), with its ids.
func (l *Linker) siloWalk(ctx context.Context, m domain.MediaServer, library, typ string, fn func(contentID string, ids []string)) error {
	q := url.Values{"type": {typ}}
	if library != "" {
		q.Set("library_id", library)
	}
	return l.siloPaged(ctx, m, "/api/v2/admin/catalog/items", q, func(raw json.RawMessage) error {
		var items []siloCatalogItem
		if err := json.Unmarshal(raw, &items); err != nil {
			return errors.New("the server's answer was not a catalog list")
		}
		for _, it := range items {
			if it.ContentID != "" {
				fn(it.ContentID, it.ids())
			}
		}
		return nil
	})
}

// siloItems maps the ids of every movie or series (typ) on Silo to its
// content id.
func (l *Linker) siloItems(ctx context.Context, m domain.MediaServer, typ string) (map[string]string, error) {
	out := map[string]string{}
	err := l.siloWalk(ctx, m, "", typ, func(item string, ids []string) {
		for _, id := range ids {
			if out[id] == "" {
				out[id] = item
			}
		}
	})
	return out, err
}

// siloIDsPerCall is how many episode ids one catalog lookup sends. Silo takes
// 200, but 200 ids make a URL near the 8 KB a reverse proxy in front of it
// often allows; 100 stays well under.
const siloIDsPerCall = 100

// siloSeriesOf maps episode content ids to their series' content ids,
// siloIDsPerCall at a time.
func (l *Linker) siloSeriesOf(ctx context.Context, m domain.MediaServer, episodes []string) (map[string]string, error) {
	out := map[string]string{}
	for start := 0; start < len(episodes); start += siloIDsPerCall {
		q := url.Values{"type": {"episode"}}
		for _, e := range episodes[start:min(start+siloIDsPerCall, len(episodes))] {
			q.Add("content_ids", e)
		}
		err := l.siloPaged(ctx, m, "/api/v2/admin/catalog/items", q, func(raw json.RawMessage) error {
			var items []siloCatalogItem
			if err := json.Unmarshal(raw, &items); err != nil {
				return errors.New("the server's answer was not a catalog list")
			}
			for _, it := range items {
				out[it.ContentID] = it.SeriesID
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// siloPlay is one completed play in Silo's playback history.
type siloPlay struct {
	UserID        string    `json:"user_id"`
	Username      string    `json:"username"`
	MediaItemID   string    `json:"media_item_id"`
	MediaType     string    `json:"media_type"`
	EndedAt       time.Time `json:"ended_at"`
	SeasonNumber  *int      `json:"season_number"`
	EpisodeNumber *int      `json:"episode_number"`
}

// siloPlays reads Silo's completed plays, of one series (series; "" for
// every title). Plays by an account deleted on Silo, which come with no
// username, are left out, as a deleted Jellyfin or Emby user drops out.
func (l *Linker) siloPlays(ctx context.Context, m domain.MediaServer, series string, fn func(siloPlay)) error {
	q := url.Values{"completed": {"true"}}
	if series != "" {
		q.Set("series_id", series)
	}
	return l.siloPaged(ctx, m, "/api/v2/admin/playback-history", q, func(raw json.RawMessage) error {
		var plays []siloPlay
		if err := json.Unmarshal(raw, &plays); err != nil {
			return errors.New("the server's answer was not a play list")
		}
		for _, p := range plays {
			if p.UserID != "" && p.Username != "" && p.MediaItemID != "" {
				fn(p)
			}
		}
		return nil
	})
}

// siloWatchPass reads who watched what on Silo: every completed play of a
// movie or an episode of a show in the Library.
func (l *Linker) siloWatchPass(ctx context.Context, m domain.MediaServer, keys map[string]int64) (*watchPass, error) {
	titleOf := func(kind string, ids []string) int64 {
		for _, id := range ids {
			if t := keys[kind+"|"+id]; t != 0 {
				return t
			}
		}
		return 0
	}
	movies, shows := map[string]int64{}, map[string]int64{}
	if err := l.siloWalk(ctx, m, "", "movie", func(item string, ids []string) { movies[item] = titleOf("movie", ids) }); err != nil {
		return nil, err
	}
	if err := l.siloWalk(ctx, m, "", "series", func(item string, ids []string) { shows[item] = titleOf("show", ids) }); err != nil {
		return nil, err
	}
	p := newWatchPass()
	var episodes []siloPlay
	err := l.siloPlays(ctx, m, "", func(pl siloPlay) {
		p.names[pl.UserID] = pl.Username
		at := pl.EndedAt.UTC()
		switch pl.MediaType {
		case "movie":
			if t := movies[pl.MediaItemID]; t != 0 {
				p.add(pl.UserID, t, 0, 0, 1, &at)
			}
		case "episode":
			if pl.SeasonNumber != nil && pl.EpisodeNumber != nil && *pl.EpisodeNumber > 0 {
				episodes = append(episodes, pl)
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if len(episodes) > 0 {
		seen := map[string]bool{}
		var ids []string
		for _, e := range episodes {
			if !seen[e.MediaItemID] {
				seen[e.MediaItemID] = true
				ids = append(ids, e.MediaItemID)
			}
		}
		series, err := l.siloSeriesOf(ctx, m, ids)
		if err != nil {
			return nil, err
		}
		for _, e := range episodes {
			if t := shows[series[e.MediaItemID]]; t != 0 {
				at := e.EndedAt.UTC()
				p.add(e.UserID, t, *e.SeasonNumber, *e.EpisodeNumber, 1, &at)
			}
		}
	}
	return p, nil
}

// siloWatchedEpisodes are the season and episode numbers of one Silo series
// that anyone finished watching.
func (l *Linker) siloWatchedEpisodes(ctx context.Context, m domain.MediaServer, series string) ([][2]int, error) {
	seen := map[[2]int]bool{}
	var out [][2]int
	err := l.siloPlays(ctx, m, series, func(pl siloPlay) {
		if pl.SeasonNumber == nil || pl.EpisodeNumber == nil {
			return
		}
		n := [2]int{*pl.SeasonNumber, *pl.EpisodeNumber}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	})
	return out, err
}
