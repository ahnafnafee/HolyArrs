package arrapi

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The Downloaders, listed the old apps' way for tools that read their
// download clients. Read only. A password or key is never read from the
// vault: a set one shows masked.

// clientKinds maps a built-in adapter to the old apps' implementation
// and display names. Plugin downloaders have none and are left out.
var clientKinds = map[string][2]string{
	"qbittorrent": {"QBittorrent", "qBittorrent"}, "sabnzbd": {"Sabnzbd", "SABnzbd"},
	"transmission": {"Transmission", "Transmission"}, "deluge": {"Deluge", "Deluge"},
	"nzbget": {"Nzbget", "NZBGet"}, "rtorrent": {"RTorrent", "rTorrent"}, "aria2": {"Aria2", "Aria2"},
}

func clientAddress(d domain.Downloader) (*url.URL, int) {
	// An address saved without a scheme still lists, as plain http.
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		u, err = url.Parse("http://" + d.URL)
	}
	if err != nil || u.Host == "" {
		return nil, 0
	}
	ssl := u.Scheme == "https"
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		port = 80
		if ssl {
			port = 443
		}
	}
	return u, port
}

func (h *handler) downloadClientOf(d domain.Downloader) (map[string]any, bool) {
	names, ok := clientKinds[d.Adapter]
	if !ok {
		return nil, false
	}
	impl := names[0]
	u, port := clientAddress(d)
	if u == nil {
		return nil, false
	}
	// Which of the two the stored secret is: SABnzbd takes a key, as does
	// qBittorrent with no sign-in name; the rest take a password.
	password, key := "", ""
	if d.SecretRef != nil {
		if d.Adapter == "sabnzbd" || d.Adapter == "qbittorrent" && d.Username == "" {
			key = maskedKey
		} else {
			password = maskedKey
		}
	}
	catName, kind := "movieCategory", "movie"
	if h.side == "sonarr" {
		catName, kind = "tvCategory", "show"
	}
	var fields []map[string]any
	// privacy marks the fields the old apps mask, so tools know to ask.
	field := func(name string, v any, privacy ...string) {
		f := map[string]any{"order": len(fields), "name": name, "value": v}
		if len(privacy) > 0 {
			f["privacy"] = privacy[0]
		}
		fields = append(fields, f)
	}
	field("host", u.Hostname())
	field("port", port)
	field("useSsl", u.Scheme == "https")
	field("urlBase", strings.Trim(u.Path, "/"))
	field("apiKey", key, "apiKey")
	field("username", d.Username, "userName")
	field("password", password, "password")
	field(catName, d.CategoryFor(kind))
	return map[string]any{
		"id": d.ID, "name": d.Name, "enable": d.State != "disabled",
		"protocol": d.Protocol, "priority": max(d.Priority, 1),
		"removeCompletedDownloads": d.AfterImport == "remove", "removeFailedDownloads": true,
		"implementation": impl, "implementationName": names[1], "configContract": impl + "Settings",
		"fields": fields, "tags": []any{},
	}, true
}

func (h *handler) downloadClients(r *http.Request, where string, args ...any) ([]map[string]any, error) {
	dls, err := database.Select[domain.Downloader](r.Context(), h.Store.Read(), "downloaders", cmp.Or(where, "removed = 0")+" ORDER BY priority, name", args...)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range dls {
		if c, ok := h.downloadClientOf(d); ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (h *handler) listDownloadClients(w http.ResponseWriter, r *http.Request) {
	out, err := h.downloadClients(r, "")
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) getDownloadClient(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := h.downloadClients(r, "removed = 0 AND id = ?", id)
	if err != nil {
		internalError(w, err)
		return
	}
	if len(out) == 0 {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, out[0])
}

// InfiniDysk appends a random nonce to the listed base and waits for
// an authenticated SAB call there. Never send the saved key to an
// arbitrary path supplied by an Arr client.
var probeMarker = regexp.MustCompile("^infinidysk-probe-[0-9a-fA-F]{32}$")

func (h *handler) testDownloadClient(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64
		Fields []struct {
			Name  string
			Value any
		}
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	var d domain.Downloader
	err := database.Get(ctx, h.Store.Read(), "downloaders", in.ID, &d)
	if errors.Is(err, database.ErrNotFound) || err == nil && (d.Removed || d.State == "disabled" || d.Adapter != "sabnzbd") {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	f := map[string]any{}
	for _, field := range in.Fields {
		f[field.Name] = field.Value
	}
	u, port := clientAddress(d)
	if u == nil || f["host"] != u.Hostname() || f["port"] != float64(port) || f["useSsl"] != (u.Scheme == "https") {
		refuse(w, failure{PropertyName: "Host", ErrorMessage: "Use the saved Downloader address."})
		return
	}
	base := strings.Trim(u.Path, "/")
	path, ok := f["urlBase"].(string)
	if !ok || path != base {
		marker, found := strings.CutPrefix(path, base+"/")
		if !found || !probeMarker.MatchString(marker) {
			refuse(w, failure{PropertyName: "UrlBase", ErrorMessage: "Use the saved Downloader path."})
			return
		}
		u.Path = strings.TrimRight(u.Path, "/") + "/" + marker
	}
	if h.Downloads == nil || h.Downloads() == nil {
		message(w, http.StatusServiceUnavailable, "Downloads are not running in HolyArrs right now.")
		return
	}
	d.URL = u.String()
	engine, err := h.Downloads().EngineFor(ctx, d)
	if err == nil {
		_, err = engine.Health(ctx)
	}
	if err != nil {
		refuse(w, failure{ErrorMessage: "Could not connect to the saved SABnzbd Downloader."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}
