package arrapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// Prowlarr signs in once as each app and sends every site to each. One
// Source holds them all, serving every kind sent. Per app it keeps the
// entry as sent, and the app's own id when that is not the Source's: a
// pair folded on upgrade keeps the id the second app already knows.

var arrSides = []string{"sonarr", "radarr", "lidarr"}

// sideWrite keeps two apps' writes of one site from crossing.
var sideWrite sync.Mutex

func bodyKey(side string) string { return "old_app_" + side }
func idKey(side string) string   { return "old_app_id_" + side }

// sidesOf lists the apps that sent this Source.
func sidesOf(extra map[string]string) []string {
	var out []string
	for _, s := range arrSides {
		if extra[bodyKey(s)] != "" {
			out = append(out, s)
		}
	}
	return out
}

func kindOf(side string) string { return (&handler{side: side}).sourceKind() }

// kindsOf are the kinds of the apps that sent this Source.
func kindsOf(sides []string) []string {
	var out []string
	for _, k := range sources.AllKinds {
		if slices.ContainsFunc(sides, func(s string) bool { return kindOf(s) == k }) {
			out = append(out, k)
		}
	}
	return out
}

// sameKinds compares two kind lists in any order.
func sameKinds(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// remoteID is the id this app knows the Source by.
func (h *handler) remoteID(src domain.Source) int64 {
	if n := atoi64(src.Extra[idKey(h.side)]); n > 0 {
		return n
	}
	return src.ID
}

// ownSource reads the Source this app knows as id. Any other gives
// database.ErrNotFound.
func (h *handler) ownSource(ctx context.Context, id int64) (domain.Source, error) {
	found, err := database.Select[domain.Source](ctx, h.Store.Read(), "sources",
		"json_extract(extra, '$."+bodyKey(h.side)+"') IS NOT NULL AND coalesce(json_extract(extra, '$."+idKey(h.side)+"'), CAST(id AS TEXT)) = ?",
		strconv.FormatInt(id, 10))
	if err != nil || len(found) == 0 {
		if err == nil {
			err = database.ErrNotFound
		}
		return domain.Source{}, err
	}
	return found[0], nil
}

// otherAppSource finds the Source another app made for the site pushed:
// the same format, name and feed address. Each app has its own "Prowlarr
// Server" address, so one set by hand may name Prowlarr another way: the
// same indexer path (/<id>/api) with the same Prowlarr key is the same site.
func (h *handler) otherAppSource(ctx context.Context, p push) (domain.Source, bool, error) {
	found, err := database.Select[domain.Source](ctx, h.Store.Read(), "sources",
		"format = ? AND json_extract(extra, '$."+extraSide+"') IS NOT NULL AND json_extract(extra, '$."+bodyKey(h.side)+"') IS NULL ORDER BY id",
		p.format)
	for _, same := range []bool{true, false} {
		for _, src := range found {
			if (src.URL == p.url) != same || !sentAs(src, p.name) {
				continue
			}
			if same || feedPath(src.URL) == feedPath(p.url) && p.key != "" && h.keySame(ctx, src, p) {
				return src, true, nil
			}
		}
	}
	return domain.Source{}, false, err
}

// sentAs reports whether an app sent this Source under name.
func sentAs(src domain.Source, name string) bool {
	return slices.ContainsFunc(sidesOf(src.Extra), func(s string) bool {
		return strings.EqualFold(valueStringOf(src.Extra[bodyKey(s)], "name"), name)
	})
}

// feedPath is the path of a feed address, "" when it has none to compare.
func feedPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || strings.Trim(u.Path, "/") == "" {
		return ""
	}
	return strings.TrimRight(u.Path, "/")
}

// sent are the values one app's kept entry gave that the apps share.
type sent struct {
	url      string
	priority int
	use      domain.SourceUse
	seeders  *int
	seed     domain.SourceSeedGoal
}

func sentBy(side, kept string) sent {
	var m map[string]any
	_ = json.Unmarshal([]byte(kept), &m)
	base, _ := fieldValue(m, "baseUrl")
	path, hasPath := fieldValue(m, "apiPath")
	bs, _ := base.(string)
	ps, _ := path.(string)
	if !hasPath {
		ps = "/api"
	}
	v := sent{url: joinFeed(bs, ps), priority: 25}
	if x, ok := valueOf(m, "priority"); ok {
		if n, ok := toInt(x); ok {
			v.priority = n
		}
	}
	use := func(k string) bool { x, _ := valueOf(m, k); return toBool(x, true) }
	v.use = domain.SourceUse{Feed: use("enableRss"), AutoSearch: use("enableAutomaticSearch"), HandSearch: use("enableInteractiveSearch")}
	if x, ok := fieldValue(m, "minimumSeeders"); ok {
		if n, ok := toInt(x); ok {
			v.seeders = &n
		}
	}
	if g := (&handler{side: side}).seedGoalOf(m); g != nil {
		v.seed = *g
	}
	return v
}

func same[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// asSent is the Source as this app should see it. A shared value that is
// what another app sent reads as this app's own, so two apps that differ
// do not write over each other at every sync. A value changed in HolyArrs
// matches neither and shows as changed.
func (h *handler) asSent(src domain.Source) domain.Source {
	mine := src.Extra[bodyKey(h.side)]
	if mine == "" {
		return src
	}
	own, out := sentBy(h.side, mine), src
	var goal, was domain.SourceSeedGoal
	if src.Limits.SeedGoal != nil {
		goal, was = *src.Limits.SeedGoal, *src.Limits.SeedGoal
	}
	for _, s := range sidesOf(src.Extra) {
		if s == h.side {
			continue
		}
		o := sentBy(s, src.Extra[bodyKey(s)])
		if src.URL == o.url {
			out.URL = own.url
		}
		if src.Priority == o.priority {
			out.Priority = own.priority
		}
		if src.UseFor == o.use {
			out.UseFor = own.use
		}
		if o.seeders != nil && same(src.MinSeeders, o.seeders) && own.seeders != nil {
			out.MinSeeders = own.seeders
		}
		if same(was.Ratio, o.seed.Ratio) {
			goal.Ratio = own.seed.Ratio
		}
		if same(was.Minutes, o.seed.Minutes) {
			goal.Minutes = own.seed.Minutes
		}
		if same(was.PackMinutes, o.seed.PackMinutes) {
			goal.PackMinutes = own.seed.PackMinutes
		}
	}
	out.Limits.SeedGoal = sources.CleanSeedGoal(goal)
	return out
}

// shared turns an app's push into the change for a Source: the kinds and
// categories of the other apps stay, and so does a season or discography
// pack time that only another app can send.
func (h *handler) shared(src domain.Source, p push, name string) sources.Input {
	kind := h.sourceKind()
	sides := sidesOf(src.Extra)
	if !slices.Contains(sides, h.side) {
		sides = append(sides, h.side)
	}
	in := p.input(kind, name)
	// Another app's way to Prowlarr stays while this app's own is what it
	// sent before, so two "Prowlarr Server" addresses never take turns.
	if mine := src.Extra[bodyKey(h.side)]; src.URL != p.url && feedPath(src.URL) == feedPath(p.url) && (mine == "" || sentBy(h.side, mine).url == p.url) {
		in.URL = src.URL
	}
	in.Kinds = kindsOf(sides)
	cats := map[string][]int{}
	for _, k := range in.Kinds {
		if c, ok := src.Categories[k]; ok {
			cats[k] = c
		}
	}
	cats[kind] = p.cats
	in.Categories = cats
	if p.format == "torznab" {
		l := src.Limits
		g := *p.seedOrEmpty()
		// Shows come first: movies have no pack time, music's is its own.
		keep := h.side != "sonarr" && (slices.Contains(sides, "sonarr") || h.side == "radarr" && len(sides) > 1)
		if keep && l.SeedGoal != nil {
			g.PackMinutes = l.SeedGoal.PackMinutes
		}
		if l.SeedGoal != nil {
			g.PackRatio = l.SeedGoal.PackRatio // Prowlarr has none to send
		}
		l.SeedGoal = &g
		in.Limits = &l
	}
	in.ClearKey = p.key == "" && !p.keepKey
	return in
}

// write saves an app's push into a Source.
func (h *handler) write(ctx context.Context, src domain.Source, p push, name, given string, by domain.Actor) (domain.Source, error) {
	return sources.Change(ctx, h.Store, h.Secrets, src.ID, h.shared(src, p, name), by, func(_ *sql.Tx, s *domain.Source) error {
		s.Extra = h.extras(s.Extra, p, given)
		return nil
	})
}

// leave takes this app off a Source that another app still uses.
func (h *handler) leave(ctx context.Context, id int64, by domain.Actor) (domain.Source, error) {
	var src domain.Source
	err := h.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "sources", id, &src); err != nil {
			return err
		}
		src.Extra = maps.Clone(src.Extra)
		delete(src.Extra, bodyKey(h.side))
		delete(src.Extra, idKey(h.side))
		sides := sidesOf(src.Extra)
		src.Extra[extraSide] = sides[0]
		kind := h.sourceKind()
		src.Kinds = slices.DeleteFunc(slices.Clone(src.Kinds), func(k string) bool { return k == kind })
		if len(src.Kinds) == 0 {
			src.Kinds = kindsOf(sides)
		}
		src.Categories = maps.Clone(src.Categories)
		delete(src.Categories, kind)
		return database.Update(tx, "sources", &src, by)
	})
	return src, err
}

// deleteIndexer takes this app off a Source made here, and removes it
// once no app is left. Any other id answers 404.
func (h *handler) deleteIndexer(w http.ResponseWriter, r *http.Request) {
	if !h.mayWriteSources(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sideWrite.Lock()
	defer sideWrite.Unlock()
	src, err := h.ownSource(r.Context(), id)
	if err != nil {
		internalError(w, err)
		return
	}
	if len(sidesOf(src.Extra)) > 1 {
		out, err := h.leave(r.Context(), src.ID, actor(r))
		if err != nil {
			internalError(w, err)
			return
		}
		h.saved(out)
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	if err := sources.Remove(r.Context(), h.Store, src.ID); err != nil {
		internalError(w, err)
		return
	}
	if h.SourceRemoved != nil {
		h.SourceRemoved(src.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}
