package hooks

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Metadata is the hook a plugin answers title ratings and, when the metadata
// lookup failed, a title's texts on (sources.metadata).
const Metadata = "metadata"

func init() { Scopes[Metadata] = "sources.metadata" }

// notifyPerHour is how many messages one plugin may send through the
// owner's alerts in an hour.
const notifyPerHour = 20

type notifyLimit struct {
	mu   sync.Mutex
	sent map[string][]time.Time
}

func (n *notifyLimit) allow(plugin string, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sent == nil {
		n.sent = map[string][]time.Time{}
	}
	keep := n.sent[plugin][:0]
	for _, t := range n.sent[plugin] {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	if len(keep) >= notifyPerHour {
		n.sent[plugin] = keep
		return false
	}
	n.sent[plugin] = append(keep, now)
	return true
}

// artwork sets a title's poster or backdrop from a picture the plugin
// sends as bytes (library.artwork.set); a link is never fetched.
func (h *Handlers) artwork(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.pluginWith(w, r, "library.artwork.set"); !ok {
		return
	}
	var in struct {
		TitleID int64  `json:"title_id"`
		Kind    string `json:"kind"`
		Image   []byte `json:"image"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 12<<20)).Decode(&in); err != nil || in.TitleID <= 0 {
		webserver.Fail(w, http.StatusBadRequest, `send {"title_id": 12, "kind": "poster", "image": "<base64 JPEG or PNG>"}`)
		return
	}
	if h.SetArtwork == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "not available")
		return
	}
	if err := h.SetArtwork(r.Context(), in.TitleID, in.Kind, in.Image); err != nil {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// notify sends one message through the owner's alerts that take plugin
// messages (alerts.webhooks.send), named as coming from the plugin.
func (h *Handlers) notify(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pluginWith(w, r, "alerts.webhooks.send")
	if !ok {
		return
	}
	var in struct {
		Subject string `json:"subject"`
		Text    string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil || !shortText(in.Subject, 100, true) || !shortText(in.Text, 1000, false) {
		webserver.Fail(w, http.StatusBadRequest, `send {"subject": "...", "text": "..."}: up to 100 and 1000 characters, no markup`)
		return
	}
	if h.Notify == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "not available")
		return
	}
	if !h.notified.allow(id, time.Now()) {
		webserver.Fail(w, http.StatusTooManyRequests, "this plugin sent too many messages this hour")
		return
	}
	if err := h.Notify(r.Context(), id, in.Subject, in.Text); err != nil {
		webserver.Fail(w, http.StatusBadGateway, "the message could not be sent")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func shortText(s string, n int, need bool) bool {
	if need && strings.TrimSpace(s) == "" {
		return false
	}
	return utf8.RuneCountInString(s) <= n && !strings.ContainsAny(s, "<>\x00")
}

// PluginRatings asks each metadata plugin for a title's ratings, briefly; a
// slow or failing plugin is left out, and each score is checked.
func (r *Registry) PluginRatings(ctx context.Context, kind, id string) []metadata.ServerScore {
	var out []metadata.ServerScore
	for _, p := range r.Broker.Providers(Metadata) {
		raw, err := r.Broker.Call(ctx, p, Metadata, "ratings", map[string]string{"kind": kind, "id": id}, 2*time.Second)
		if err != nil {
			continue
		}
		var got struct {
			Scores []metadata.ServerScore `json:"scores"`
		}
		if json.Unmarshal(raw, &got) != nil {
			continue
		}
		for i, s := range got.Scores {
			if i >= 5 {
				break
			}
			if ok := checkScore(s); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func checkScore(s metadata.ServerScore) bool {
	return shortText(s.Source, 30, true) && s.Max > 0 && s.Max <= 100 && s.Value >= 0 && s.Value <= s.Max &&
		!math.IsNaN(s.Value) && s.Votes >= 0
}

// WithPluginRatings adds the plugins' ratings to a ratings reader. A source
// the server already rates is never replaced by a plugin.
func (r *Registry) WithPluginRatings(next func(ctx context.Context, kind, id string) (metadata.ServerRatings, error)) func(ctx context.Context, kind, id string) (metadata.ServerRatings, error) {
	return func(ctx context.Context, kind, id string) (metadata.ServerRatings, error) {
		var rs metadata.ServerRatings
		var err error
		if next != nil {
			rs, err = next(ctx, kind, id)
		}
		extra := r.PluginRatings(ctx, kind, id)
		if err != nil && len(extra) == 0 {
			return rs, err
		}
		have := map[string]bool{}
		for _, s := range rs.Scores {
			have[strings.ToLower(s.Source)] = true
		}
		for _, s := range extra {
			if !have[strings.ToLower(s.Source)] {
				have[strings.ToLower(s.Source)] = true
				rs.Scores = append(rs.Scores, s)
			}
		}
		return rs, nil
	}
}

// Limits on what a plugin may put on a title page.
const (
	maxOverview = 4000
	maxPeople   = 30
	maxGenres   = 8
	detailsWait = 3 * time.Second
	// detailsRetry keeps a title the plugins could not answer from slowing
	// every view of it while the metadata server is down.
	detailsRetry = time.Minute
)

// PluginDetails asks each metadata plugin for a title's texts from the
// owner's media server. It is for a title with no saved copy whose lookup
// failed. ids are the Library's own ids for the title; an answer is used
// only when it names at least one of them and none conflicts. Name, year
// and pictures are never taken.
func (r *Registry) PluginDetails(ctx context.Context, kind string, ids map[string]string) (metadata.DetailsFallback, bool) {
	providers := r.Broker.Providers(Metadata)
	missKey := kind + "|" + ids["tmdb"]
	if len(providers) == 0 {
		return metadata.DetailsFallback{}, false
	}
	if at, ok := r.detailsMissed.Load(missKey); ok && time.Since(at.(time.Time)) < detailsRetry {
		return metadata.DetailsFallback{}, false
	}
	// One wait for all plugins together: the page is already waiting on a
	// failed lookup.
	ctx, cancel := context.WithTimeout(ctx, detailsWait)
	defer cancel()
	for _, p := range providers {
		raw, err := r.Broker.Call(ctx, p, Metadata, "details", map[string]any{"kind": kind, "ids": ids}, detailsWait)
		if err != nil {
			continue
		}
		var got metadata.DetailsFallback
		if json.Unmarshal(raw, &got) != nil || !sameTitle(ids, got.IDs) {
			continue
		}
		if d, ok := cleanDetails(got); ok {
			r.detailsMissed.Delete(missKey)
			return d, true
		}
	}
	r.detailsMissed.Store(missKey, time.Now())
	return metadata.DetailsFallback{}, false
}

// sameTitle says the answer is for the asked title: one id equal, none
// different. Ids compare without case.
func sameTitle(asked, got map[string]string) bool {
	match := false
	for k, v := range got {
		want := asked[k]
		if v == "" || want == "" {
			continue
		}
		if !strings.EqualFold(v, want) {
			return false
		}
		match = true
	}
	return match
}

// cleanDetails keeps what a page may show: plain short texts, a few people
// without links or ids. It reports false when nothing is left to show.
func cleanDetails(in metadata.DetailsFallback) (metadata.DetailsFallback, bool) {
	var out metadata.DetailsFallback
	if shortText(in.Overview, maxOverview, false) {
		out.Overview = strings.TrimSpace(in.Overview)
	}
	if shortText(in.Tagline, 200, false) {
		out.Tagline = strings.TrimSpace(in.Tagline)
	}
	if shortText(in.Rating, 20, false) {
		out.Rating = strings.TrimSpace(in.Rating)
	}
	for _, g := range in.Genres {
		if len(out.Genres) < maxGenres && shortText(g, 40, true) {
			out.Genres = append(out.Genres, strings.TrimSpace(g))
		}
	}
	if in.RuntimeMinutes > 0 && in.RuntimeMinutes <= 1500 {
		out.RuntimeMinutes = in.RuntimeMinutes
	}
	if in.Score > 0 && in.Score <= 10 && !math.IsNaN(in.Score) && in.Votes >= 0 {
		out.Score, out.Votes = in.Score, in.Votes
	}
	for _, p := range in.People {
		if len(out.People) == maxPeople {
			break
		}
		switch p.Role {
		case "actor", "director", "creator":
		default:
			continue
		}
		if shortText(p.Name, 100, true) && shortText(p.Character, 100, false) {
			out.People = append(out.People, metadata.DetailPerson{Name: strings.TrimSpace(p.Name), Role: p.Role, Character: strings.TrimSpace(p.Character)})
		}
	}
	return out, out.Overview != "" || out.Tagline != "" || len(out.People) > 0 || len(out.Genres) > 0
}
