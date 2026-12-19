package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

// Limits on a list plugin's answers. A list past them is refused whole, so a
// read never adds half a list and then forgets the rest.
const (
	maxListEntries = 5000
	maxPluginLists = 200
)

// Title ids as the list services give them; anything else is dropped so a
// plugin can't slip a lookup of another kind into the add path.
var (
	listTMDBRe = regexp.MustCompile(`^[0-9]{1,12}$`)
	listTVDBRe = regexp.MustCompile(`^[0-9]{1,12}$`)
	listIMDBRe = regexp.MustCompile(`^tt[0-9]{1,12}$`)
)

// PluginLists asks the plugins that read Outside lists through the Broker.
// It implements requests.ListSource.
type PluginLists struct {
	Broker *Broker
	// Wait is how long a read waits for the plugin; 0 means 30 seconds.
	// The picker asks each plugin for at most 5 seconds.
	Wait time.Duration
	// Name is a plugin's display name; nil or "" leaves its id.
	Name func(plugin string) string
}

var _ requests.ListSource = (*PluginLists)(nil)

func (p *PluginLists) call(ctx context.Context, plugin, op string, in, out any, wait time.Duration) error {
	raw, err := p.Broker.Call(ctx, plugin, Lists, op, in, wait)
	if errors.Is(err, ErrNoProvider) {
		return requests.ErrPluginNotRunning
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("the plugin's answer could not be read")
	}
	return nil
}

// Lists asks every running list plugin, in id order, which lists it offers.
// A plugin that fails or is slow is left out.
func (p *PluginLists) Lists(ctx context.Context) ([]requests.PluginList, error) {
	ids := p.Broker.Providers(Lists)
	slices.Sort(ids)
	// Plugins are asked side by side, so one slow plugin costs the picker 5 s, not 5 s each.
	type offer struct {
		Ref       string `json:"ref"`
		Name      string `json:"name"`
		TitleKind string `json:"title_kind"`
	}
	got := make([][]offer, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var in []offer
			if err := p.call(ctx, id, "lists", nil, &in, 5*time.Second); err == nil && len(in) <= maxPluginLists {
				got[i] = in
			}
		}()
	}
	wg.Wait()
	out := []requests.PluginList{}
	for i, id := range ids {
		name := id
		if p.Name != nil {
			if n := strings.TrimSpace(p.Name(id)); n != "" {
				name = n
			}
		}
		for _, l := range got[i] {
			ref := strings.TrimSpace(l.Ref)
			if ref == "" || len(ref) > 200 || strings.ContainsAny(ref, "\x00\r\n") || (l.TitleKind != "movie" && l.TitleKind != "show") {
				continue
			}
			label := oneLine(clip(strings.TrimSpace(l.Name), 80))
			if label == "" {
				label = ref
			}
			out = append(out, requests.PluginList{Plugin: id, PluginName: name, Ref: ref, Name: label, TitleKind: l.TitleKind})
		}
	}
	return out, nil
}

// Entries reads one list. Entries with no id HolyArrs can look up keep only
// their name, so the sync counts them as skipped rather than guessing.
func (p *PluginLists) Entries(ctx context.Context, plugin, ref, titleKind, since string) ([]requests.PluginListEntry, bool, error) {
	w := p.Wait
	if w <= 0 {
		w = 30 * time.Second
	}
	var in struct {
		Entries []struct {
			TMDB string `json:"tmdb"`
			IMDB string `json:"imdb"`
			TVDB string `json:"tvdb"`
			Name string `json:"name"`
		} `json:"entries"`
		Unchanged bool `json:"unchanged"`
	}
	ask := map[string]string{"ref": ref, "title_kind": titleKind}
	if since != "" {
		ask["since"] = since
	}
	if err := p.call(ctx, plugin, "entries", ask, &in, w); err != nil {
		return nil, false, err
	}
	if in.Unchanged {
		return nil, true, nil
	}
	if len(in.Entries) > maxListEntries {
		return nil, false, fmt.Errorf("the plugin gave too many entries (over %d)", maxListEntries)
	}
	out := make([]requests.PluginListEntry, 0, len(in.Entries))
	for _, e := range in.Entries {
		v := requests.PluginListEntry{Name: oneLine(clip(strings.TrimSpace(e.Name), 200))}
		if listTMDBRe.MatchString(e.TMDB) {
			v.TMDB = e.TMDB
		}
		if listIMDBRe.MatchString(e.IMDB) {
			v.IMDB = e.IMDB
		}
		if listTVDBRe.MatchString(e.TVDB) {
			v.TVDB = e.TVDB
		}
		if v.TMDB == "" && v.IMDB == "" && v.TVDB == "" && v.Name == "" {
			continue
		}
		out = append(out, v)
	}
	return out, false, nil
}
