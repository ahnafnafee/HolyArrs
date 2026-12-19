package requests

// A plugin can read an outside list for HolyArrs: the plugin only fetches
// the entries, and everything after (the never-add list, Requests, 4K,
// folders and rules) stays here, so a list behaves the same whoever reads it.

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ListPlugin is a list a plugin reads. Its ref is plugin://<id>/<list>,
// the list part being the plugin's own name for it.
const ListPlugin = "plugin_list"

const pluginListPrefix = "plugin://"

var (
	// ErrPluginListsOff means the held-back switch for plugin lists is off.
	ErrPluginListsOff = errors.New("lists from plugins are not turned on")
	// ErrPluginNotRunning means the plugin that reads a list is stopped or
	// not polling; the list keeps what it added.
	ErrPluginNotRunning = errors.New("plugin not running")
)

// pluginIDRe is a plugin id as the manifest allows it.
var pluginIDRe = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// PluginList is one list a running plugin offers. Ref is the plugin's own.
type PluginList struct {
	Plugin     string `json:"plugin"`
	PluginName string `json:"plugin_name"`
	Ref        string `json:"ref"`
	Name       string `json:"name"`
	TitleKind  string `json:"title_kind"`
}

// PluginListEntry is one movie or show a plugin read off a list.
type PluginListEntry struct {
	TMDB, IMDB, TVDB, Name string
}

// ListSource asks the plugins that serve lists. Lists leaves out a plugin
// that does not answer. Entries gets since, the time of the last clean read
// ("" when the whole list is needed). It answers unchanged when the plugin says the
// list is the same as at its last read, and ErrPluginNotRunning when the
// plugin can't be asked.
type ListSource interface {
	Lists(ctx context.Context) ([]PluginList, error)
	Entries(ctx context.Context, plugin, ref, titleKind, since string) (entries []PluginListEntry, unchanged bool, err error)
}

// splitPluginRef cuts a stored plugin list ref into the plugin id and its
// own list name.
func splitPluginRef(ref string) (plugin, list string, ok bool) {
	rest, found := strings.CutPrefix(ref, pluginListPrefix)
	if !found {
		return "", "", false
	}
	plugin, list, _ = strings.Cut(rest, "/")
	if !pluginIDRe.MatchString(plugin) || list == "" || len(list) > 200 || strings.ContainsFunc(list, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", "", false
	}
	return plugin, list, true
}

// fetchPlugin reads a plugin list through the plugin that serves it.
func (s *OutsideLists) fetchPlugin(ctx context.Context, l domain.OutsideList) ([]entry, bool, error) {
	if s.Plugins == nil {
		return nil, false, ErrPluginListsOff
	}
	plugin, list, ok := splitPluginRef(l.Ref)
	if !ok {
		return nil, false, ErrPluginRef
	}
	// "unchanged" may only stand in for a read that went through: otherwise a
	// re-added list stays empty and a failed title is never tried again.
	since := ""
	if l.LastSyncedAt != nil && l.LastError == "" {
		since = database.FormatTime(*l.LastSyncedAt)
	}
	got, unchanged, err := s.Plugins.Entries(ctx, plugin, list, l.TitleKind, since)
	if err == nil && unchanged && since == "" {
		err = errors.New("the plugin answered unchanged when the whole list was asked for")
	}
	if err != nil || unchanged {
		return nil, unchanged, err
	}
	out := make([]entry, 0, len(got))
	for _, g := range got {
		out = append(out, entry{tmdb: g.TMDB, imdb: g.IMDB, tvdb: g.TVDB, name: g.Name})
	}
	return out, false, nil
}

// listPlugins answers the lists running plugins offer, each with the ref a
// saved list stores. Without the switch the route is not there.
func (h *OutsideListHandlers) listPlugins(w http.ResponseWriter, r *http.Request) {
	if h.Plugins == nil {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return
	}
	ls, err := h.Plugins.Lists(r.Context())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	out := []PluginList{}
	for _, l := range ls {
		l.Ref = pluginListPrefix + l.Plugin + "/" + l.Ref
		if _, _, ok := splitPluginRef(l.Ref); ok {
			out = append(out, l)
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"lists": out})
}

// pluginListsOff refuses a plugin list while the switch is off.
func (h *OutsideListHandlers) pluginListsOff(w http.ResponseWriter, kind string) bool {
	if kind == ListPlugin && h.Plugins == nil {
		webserver.Fail(w, http.StatusBadRequest, ErrPluginListsOff.Error())
		return true
	}
	return false
}
