package downloads

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Push updates for the Downloads page (setting downloads.sync = on): the
// background reader's publisher calls PublishDL with one client's state
// before and after a window, and this file turns that into keyed row
// patches on /live topic "dl".
//
// Who receives what:
//   - managers: every row of the client (HolyArrs' own rows get their live
//     numbers; outside rows get whole rows when new, changed fields after);
//   - everyone else: only HolyArrs' own rows tied to titles they asked for,
//     live numbers only. Outside torrents never reach them.
//
// A non-manager with a stream open gets a patch for every window of the
// client, empty when none of their rows moved, so their rev chain has no
// holes; the browser drops nothing and reads its page again on any gap.

// LiveKey is a row's key in patches: "<downloader id>:<external id>".
func LiveKey(downloaderID int64, externalID string) string {
	return strconv.FormatInt(downloaderID, 10) + ":" + strings.ToLower(externalID)
}

// ownNumbers are the fields of a HolyArrs row a patch may move: the client's
// live numbers. State, phase and words come from the Manager's own writes,
// which reach the page through the "download" event and a page read.
// ownLabels are the client's category and tags on one of HolyArrs' own rows.
func ownLabels(j Job) map[string]any {
	m := map[string]any{"category": nil, "tags": nil}
	if j.Category != "" {
		m["category"] = j.Category
	}
	if len(j.Tags) > 0 {
		m["tags"] = j.Tags
	}
	return m
}

func ownNumbers(j Job) map[string]any {
	m := map[string]any{
		"progress": j.Progress, "speed": j.Speed, "up_speed": j.UpSpeed, "seeds": j.Seeds, "peers": j.Peers,
		"seeds_total": j.SeedsTotal, "peers_total": j.PeersTotal, "ratio": j.Ratio, "eta": nil, "availability": nil,
	}
	if j.Availability != nil && j.Progress < 1 {
		m["availability"] = *j.Availability
	}
	if j.ETA > 0 {
		m["eta"] = j.ETA
	}
	return m
}

// rowFields is a row as the page reads it, field by field.
func rowFields(row DownloadRow) map[string]any {
	b, _ := json.Marshal(row)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	delete(m, "updated_at")
	return m
}

// changed lists the fields of cur that differ from prev; a field gone from
// cur reads as null.
func changed(prev, cur map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range cur {
		if p, ok := prev[k]; !ok || !reflect.DeepEqual(p, v) {
			out[k] = v
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			out[k] = nil
		}
	}
	return out
}

// outsideChanged lists the fields of an outside row that differ between two
// reads of its job. Most changed jobs differ only in values no row shows
// (seeding time), so the rows are compared before they are turned into fields.
func outsideChanged(d domain.Downloader, prev, cur Job) map[string]any {
	a, b := clientRow(d, prev), clientRow(d, cur)
	b.UpdatedAt = a.UpdatedAt
	if reflect.DeepEqual(a, b) {
		return nil
	}
	return changed(rowFields(a), rowFields(b))
}

// dlOwn is what the page's own rows are, for one patch.
type dlOwn struct {
	keys  map[string]bool           // keys of the newest own rows (the page's list)
	users map[string]map[int64]bool // key -> people whose asks it serves
}

// ownPeopleSQL selects external_id as stored: with lower() SQLite takes the
// lower(external_id) index and reads every Download of the Downloader.
const ownPeopleSQL = `SELECT DISTINCT d.external_id, p.user_id FROM downloads d, json_each(d.slot_ids) j
	JOIN slots s ON s.id = j.value JOIN items i ON i.id = s.item_id JOIN asks a ON a.title_id = i.title_id JOIN ask_people p ON p.ask_id = a.id
	WHERE d.downloader_id = ? AND d.external_id IN (SELECT value FROM json_each(?))`

// ownRows reads which keys of client id are HolyArrs' own rows on the page
// and, when anyone but a manager watches, whose asks each serves.
func (a *Web) ownRows(ctx context.Context, id int64, ids []string, people bool) dlOwn {
	o := dlOwn{keys: map[string]bool{}, users: map[string]map[int64]bool{}}
	db := a.read()
	// The same list the view shows: the newest 100 live downloads, plus any
	// open download however old. A cleaned row is not on the page, even when
	// the Downloader still lists its job.
	if exts, err := ownWindowExternalIDs(ctx, db, id, ids, 100); err == nil {
		for _, ext := range exts {
			o.keys[LiveKey(id, ext)] = true
		}
	}
	if !people || len(ids) == 0 {
		return o
	}
	rs, err := db.QueryContext(ctx, ownPeopleSQL, id, idForms(ids))
	if err != nil {
		return o
	}
	defer rs.Close()
	for rs.Next() {
		var ext string
		var uid int64
		if rs.Scan(&ext, &uid) == nil {
			k := LiveKey(id, ext)
			if o.users[k] == nil {
				o.users[k] = map[int64]bool{}
			}
			o.users[k][uid] = true
		}
	}
	return o
}

// PublishDL is the publisher's Build: one patch per audience for client id
// going from prev (at fromRev) to cur (at toRev).
func (a *Web) PublishDL(ctx context.Context, id int64, fromRev, toRev uint64, prev, cur map[string]Job) {
	if a.Live == nil || !a.syncOn() {
		return
	}
	var d domain.Downloader
	if n, ok := a.downloaderNames(ctx)[id]; ok {
		d = n
	} else {
		return
	}
	viewers := a.Live.Viewers()
	ch := Diff(prev, cur)
	keyOf := func(ext string) string { return LiveKey(id, ext) }
	var moved []string
	for _, ext := range ch.Added {
		moved = append(moved, ext)
	}
	for _, fc := range ch.Changed {
		moved = append(moved, fc.ID)
	}
	own := a.ownRows(ctx, id, moved, len(viewers) > 0)
	outsideShown := d.Protocol == "torrent" || d.Protocol == "usenet" && a.DLSync.SABOutside(ctx)
	boot := a.Live.Boot()

	mgr := Patch{Kind: KindPatch, Boot: boot, Client: id, FromRev: fromRev, ToRev: toRev, Totals: a.dlTotals()}
	per := map[int64]*Patch{}
	for _, uid := range viewers {
		per[uid] = &Patch{Kind: KindPatch, Boot: boot, Client: id, FromRev: fromRev, ToRev: toRev}
	}
	var added []DownloadRow
	upsertOwn := func(k string, p, c Job, isNew bool) {
		f, lf := ownNumbers(c), ownLabels(c)
		if !isNew {
			f, lf = changed(ownNumbers(p), f), changed(ownLabels(p), lf)
		}
		if len(f) > 0 {
			f["key"] = k
			for uid := range own.users[k] {
				if pp := per[uid]; pp != nil {
					pp.Upsert = append(pp.Upsert, f)
				}
			}
		}
		// Category and tags go only to people who manage the Library.
		if len(f)+len(lf) == 0 {
			return
		}
		mf := maps.Clone(f)
		maps.Copy(mf, lf)
		mf["key"] = k
		mgr.Upsert = append(mgr.Upsert, mf)
	}
	for _, ext := range ch.Added {
		k, c := keyOf(ext), cur[ext]
		switch {
		case isStandaloneSearchCategory(c.Category):
			mgr.Refresh = true
		case own.keys[k]:
			upsertOwn(k, Job{}, c, true)
		case outsideShown:
			row := clientRow(d, c)
			row.LiveKey = k
			added = append(added, row)
		}
	}
	if len(added) > 0 {
		hidden := hiddenKeys(ctx, a.read())
		added = slices.DeleteFunc(added, func(r DownloadRow) bool { return hidden[clientKey{id, strings.ToLower(r.Hash)}] })
	}
	if len(added) > 0 {
		added = goneRows(added, a.knownTitles(ctx, id, added))
		a.linkedTitles(ctx, id, added)
		a.rowOwners(ctx, added)
		for _, row := range added {
			f := rowFields(row)
			f["key"] = row.LiveKey
			mgr.Upsert = append(mgr.Upsert, f)
		}
	}
	for _, fc := range ch.Changed {
		k, p, c := keyOf(fc.ID), prev[fc.ID], cur[fc.ID]
		switch {
		case isStandaloneSearchCategory(p.Category) || isStandaloneSearchCategory(c.Category):
			mgr.Refresh = true
		case own.keys[k]:
			upsertOwn(k, p, c, false)
		case outsideShown:
			f := outsideChanged(d, p, c)
			if len(f) > 0 {
				f["key"] = k
				mgr.Upsert = append(mgr.Upsert, f)
			}
		}
	}
	for _, ext := range ch.Removed {
		if isStandaloneSearchCategory(prev[ext].Category) {
			mgr.Refresh = true
			continue
		}
		// HolyArrs' own rows leave the page through the Manager's writes.
		if k := keyOf(ext); !own.keys[k] && outsideShown {
			mgr.Remove = append(mgr.Remove, k)
		}
	}
	key := strconv.FormatInt(id, 10)
	a.Live.PublishDL(key, mgr, nil)
	uids := make([]int64, 0, len(per))
	for uid := range per {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for _, uid := range uids {
		a.Live.PublishDLUser(key, per[uid], uid)
	}
}

// dlTotals adds up every client's speeds in the reader's snapshots.
func (a *Web) dlTotals() *PatchTotals {
	t := &PatchTotals{}
	for id := range a.DLSync.Store.Revs() {
		for _, j := range a.DLSync.Store.Current(id).Items {
			if isStandaloneSearchCategory(j.Category) {
				continue
			}
			if j.State == StateDownloading {
				t.Speed += j.Speed
			}
			t.UpSpeed += j.UpSpeed
		}
	}
	return t
}

// dlHealthSent remembers the health last sent per client.
type dlHealthSent struct {
	mu   sync.Mutex
	last map[int64]string
}

// PublishDLHealth is the publisher's Health: a health event (managers only)
// for each client whose health word or staleness changed.
func (a *Web) PublishDLHealth(ctx context.Context) {
	if a.Live == nil || !a.syncOn() {
		return
	}
	if !a.Live.HasManagers() {
		a.dlHealth.mu.Lock()
		a.dlHealth.last = nil
		a.dlHealth.mu.Unlock()
		return
	}
	boot := a.Live.Boot()
	sab := a.DLSync.SABOutside(ctx)
	a.dlHealth.mu.Lock()
	defer a.dlHealth.mu.Unlock()
	if a.dlHealth.last == nil {
		a.dlHealth.last = map[int64]string{}
	}
	for _, d := range a.downloaderNames(ctx) {
		if d.Removed {
			delete(a.dlHealth.last, d.ID)
			continue
		}
		if !(d.Protocol == "torrent" || sab && d.Protocol == "usenet") {
			continue
		}
		h := syncHealth(d, a.DLSync.Store.Meta(d.ID))
		sig := h.Health + "/" + strconv.FormatBool(h.Stale)
		if a.dlHealth.last[d.ID] == sig {
			continue
		}
		a.dlHealth.last[d.ID] = sig
		p := Patch{Kind: KindHealth, Boot: boot, Client: d.ID, Health: h.Health, Name: h.Name, Stale: h.Stale}
		if !h.SeenAt.IsZero() {
			t := h.SeenAt.UTC().Truncate(time.Second)
			p.SeenAt = &t
		}
		a.Live.PublishDL("h"+strconv.FormatInt(d.ID, 10), p, nil)
	}
}
