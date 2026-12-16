package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// Limits on a media server plugin's answers. A page or list past them is
// refused whole rather than cut, so a pass never keeps half an answer.
const (
	maxServerRows      = 5000
	maxServerLibraries = 200
	maxLibraryPaths    = 50
	maxPlays           = 100000
)

// serverIDRe is one title id as the media servers name them: tmdb:603,
// tvdb:100 or imdb:tt0133093.
var serverIDRe = regexp.MustCompile(`^(tmdb|tvdb|imdb):[A-Za-z0-9]{1,30}$`)

// PluginServer is a media server served by a plugin through the Broker.
// It implements mediaservers.Provider.
type PluginServer struct {
	Broker *Broker
	Plugin string
	// Wait is how long one call waits for the plugin; 0 means 30 seconds.
	Wait time.Duration
}

var _ mediaservers.Provider = (*PluginServer)(nil)

// RefreshFolder is one folder a media server plugin is asked to look at
// again; Change is Created, Modified or Deleted, Kind movie, show or artist.
type RefreshFolder struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	Kind   string `json:"kind,omitempty"`
}

func (s *PluginServer) call(ctx context.Context, op string, in, out any) error {
	w := s.Wait
	if w <= 0 {
		w = 30 * time.Second
	}
	raw, err := s.Broker.Call(ctx, s.Plugin, MediaServer, op, in, w)
	if errors.Is(err, ErrNoProvider) {
		return fmt.Errorf("%w (%w)", mediaservers.ErrPluginDown, err)
	}
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("the plugin's answer could not be read")
	}
	return nil
}

// Health is the server's name and version, as the plugin says them.
func (s *PluginServer) Health(ctx context.Context) (string, error) {
	var v struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := s.call(ctx, "health", nil, &v); err != nil {
		return "", err
	}
	line := oneLine(clip(strings.TrimSpace(v.Name), 60) + " " + clip(strings.TrimSpace(v.Version), 60))
	if line == "" {
		line = "Plugin server"
	}
	return line, nil
}

// Libraries lists the server's movie, show and music libraries.
func (s *PluginServer) Libraries(ctx context.Context) ([]mediaservers.Library, error) {
	var in []struct {
		Key   string   `json:"key"`
		Title string   `json:"title"`
		Kind  string   `json:"kind"`
		Paths []string `json:"paths"`
	}
	if err := s.call(ctx, "libraries", nil, &in); err != nil {
		return nil, err
	}
	if len(in) > maxServerLibraries {
		return nil, errors.New("the plugin listed too many libraries")
	}
	out := []mediaservers.Library{}
	for _, l := range in {
		key := strings.TrimSpace(l.Key)
		if key == "" || len(key) > 200 || strings.ContainsAny(key, "\r\n") || (l.Kind != "movie" && l.Kind != "show" && l.Kind != "music") {
			continue
		}
		lib := mediaservers.Library{Key: key, Title: oneLine(clip(l.Title, 200)), Kind: l.Kind, Paths: []string{}}
		for _, p := range l.Paths {
			if len(lib.Paths) < maxLibraryPaths && p != "" && len(p) <= 4096 && !strings.ContainsAny(p, "\x00\r\n") {
				lib.Paths = append(lib.Paths, p)
			}
		}
		out = append(out, lib)
	}
	return out, nil
}

// Refresh asks the server to look at each folder again.
func (s *PluginServer) Refresh(ctx context.Context, us []mediaservers.Update) error {
	if len(us) == 0 {
		return nil
	}
	fs := make([]RefreshFolder, 0, len(us))
	for _, u := range us {
		fs = append(fs, RefreshFolder{Path: u.Path, Change: u.Change, Kind: u.Kind})
	}
	return s.call(ctx, "refresh", map[string]any{"folders": fs}, nil)
}

// People are the server's accounts.
func (s *PluginServer) People(ctx context.Context) ([]mediaservers.PluginPerson, error) {
	var in []mediaservers.PluginPerson
	if err := s.call(ctx, "people", nil, &in); err != nil {
		return nil, err
	}
	if len(in) > maxServerRows {
		return nil, errors.New("the plugin listed too many people")
	}
	out := []mediaservers.PluginPerson{}
	seen := map[string]bool{}
	for _, p := range in {
		id := strings.TrimSpace(p.ID)
		if id == "" || len(id) > 200 || strings.ContainsAny(id, "\r\n") || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, mediaservers.PluginPerson{ID: id, Name: oneLine(clip(p.Name, 200))})
	}
	return out, nil
}

// WatchHistory is one page of what every account watched.
func (s *PluginServer) WatchHistory(ctx context.Context, cursor string) (mediaservers.WatchPage, error) {
	var in struct {
		Plays []struct {
			Account     string   `json:"account"`
			AccountName string   `json:"account_name"`
			Kind        string   `json:"kind"`
			IDs         []string `json:"ids"`
			Season      int      `json:"season"`
			Episode     int      `json:"episode"`
			Plays       int      `json:"plays"`
			LastPlayed  string   `json:"last_played"`
		} `json:"plays"`
		Next string `json:"next"`
	}
	if err := s.call(ctx, "watch_history", map[string]string{"cursor": cursor}, &in); err != nil {
		return mediaservers.WatchPage{}, err
	}
	if len(in.Plays) > maxServerRows {
		return mediaservers.WatchPage{}, errors.New("the plugin gave too many watch history rows in one page")
	}
	if len(in.Next) > 500 {
		return mediaservers.WatchPage{}, errors.New("the plugin gave a watch history cursor that is too long")
	}
	page := mediaservers.WatchPage{Next: in.Next}
	for _, p := range in.Plays {
		acc := strings.TrimSpace(p.Account)
		if acc == "" || len(acc) > 200 || strings.ContainsAny(acc, "\r\n") || (p.Kind != "movie" && p.Kind != "episode") || p.Season < 0 || p.Episode < 0 {
			continue
		}
		if p.Kind == "episode" && p.Episode < 1 {
			continue
		}
		w := mediaservers.WatchPlay{Account: acc, AccountName: oneLine(clip(p.AccountName, 200)), Kind: p.Kind, Plays: min(max(p.Plays, 1), maxPlays)}
		if p.Kind == "episode" {
			w.Season, w.Episode = p.Season, p.Episode
		}
		for _, id := range p.IDs {
			if serverIDRe.MatchString(id) && len(w.IDs) < 5 {
				w.IDs = append(w.IDs, id)
			}
		}
		if len(w.IDs) == 0 {
			continue
		}
		w.Last = playedAt(p.LastPlayed)
		page.Plays = append(page.Plays, w)
	}
	return page, nil
}

// ItemLink is where the movie or show opens on the server; only http and
// https links are taken.
func (s *PluginServer) ItemLink(ctx context.Context, kind string, ids []string) (string, error) {
	var v struct {
		URL string `json:"url"`
	}
	if err := s.call(ctx, "item_link", map[string]any{"kind": kind, "ids": ids}, &v); err != nil {
		return "", err
	}
	raw := strings.TrimSpace(v.URL)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2000 || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the plugin gave a link that is not an http or https address")
	}
	return u.String(), nil
}

// playedAt reads an RFC 3339 time or a plain date; anything else, or a
// time more than a day ahead, counts as no date.
func playedAt(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		if t, err = time.Parse(time.DateOnly, s); err != nil {
			return nil
		}
	}
	if t.Year() < 1970 || t.After(time.Now().Add(24*time.Hour)) {
		return nil
	}
	t = t.UTC()
	return &t
}

// oneLine keeps a plugin's text on one line.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s))
}
