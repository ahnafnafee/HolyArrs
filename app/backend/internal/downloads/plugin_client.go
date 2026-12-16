package downloads

import (
	"regexp"
	"strings"
	"unicode"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var pluginIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// PluginAdapter says whether adapter is a download client a plugin serves:
// plugin-torrent, plugin-usenet, or plugin for a download type the plugin
// brings itself.
func PluginAdapter(adapter string) bool {
	return adapter == "plugin-torrent" || adapter == "plugin-usenet" || adapter == "plugin"
}

// PluginID reads the plugin id from a plugin download client's address,
// plugin://<id>.
func PluginID(raw string) (string, bool) {
	id, ok := strings.CutPrefix(raw, "plugin://")
	return id, ok && pluginIDRe.MatchString(id)
}

// pluginKey says s can be a plugin client's key for one item: any short text
// without control characters (slskd uses UUIDs).
func pluginKey(s string) bool {
	return s != "" && len(s) <= 500 && strings.IndexFunc(s, unicode.IsControl) < 0
}

// clientItemKey checks a request's id for one item of dr, and gives it back the way
// the client takes it.
func clientItemKey(dr domain.Downloader, id string) (string, error) {
	switch {
	case PluginAdapter(dr.Adapter):
		// A plugin's key goes back to it exactly as it wrote it.
		if pluginKey(id) {
			return id, nil
		}
	case dr.Protocol == "torrent":
		if h, err := qbitHash(id); err == nil {
			return h, nil
		}
	case dr.Protocol == "usenet":
		// A Usenet job id goes out exactly as the client wrote it.
		if h, err := UsenetID(id); err == nil {
			return h, nil
		}
	default:
		return "", ErrNotSupported
	}
	return "", ErrNotFound
}
