package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// With downloads_auto_import on, a torrent added outside HolyArrs that sits in
// one of the Downloader's HolyArrs categories, has a sure or confirmed title
// link and has finished gets a Download of its own, so the normal import runs.
// The Download has no Release, so nothing removes, moves or searches because of
// it. Only copies the Library does not have are filled.

// settingAutoImport is downloads_auto_import (group links), off by default.
const settingAutoImport = "downloads_auto_import"

const (
	adoptEvery = 30 * time.Second
	adoptMax   = 10 // torrents taken in one pass
	outsideWhy = "added outside HolyArrs"
)

// emptySlot is the SQL for a Slot (s) an outside torrent may fill: nothing on
// disk, nothing on its way, and a Library folder HolyArrs may write to.
var emptySlot = `s.state IN ('wanted', 'not_out_yet') AND s.file_id IS NULL AND ` + NoDownloadWaitedSQL("s.active_download_id") + `
	AND EXISTS (SELECT 1 FROM versions v JOIN library_folders f ON f.id = v.library_folder_id WHERE v.id = s.version_id AND f.look_only = 0)
	AND EXISTS (SELECT 1 FROM items i JOIN titles t ON t.id = i.title_id WHERE i.id = s.item_id AND t.state != 'removed')`

type outsideLink struct {
	downloader int64
	hash       string
}

// The items come first (CROSS JOIN): SQLite would else read every Slot without
// a file again for each torrent.
var adoptOutsideSQL = `SELECT l.downloader_id, l.hash FROM client_links l
		WHERE l.state = 'linked' AND l.title_id IS NOT NULL
		AND lower(l.hash) NOT IN (SELECT lower(external_id) FROM downloads)
		AND EXISTS (SELECT 1 FROM items i CROSS JOIN slots s ON s.item_id = i.id WHERE i.title_id = l.title_id AND ` + emptySlot + `)
		ORDER BY l.downloader_id, l.hash`

func (m *Manager) adoptOutside(ctx context.Context) {
	if m.Store == nil || !m.storeOn() {
		return
	}
	db := m.Store.Read()
	var on string
	_ = db.QueryRowContext(ctx, "SELECT value FROM settings WHERE grp = 'links' AND key = ?", settingAutoImport).Scan(&on)
	if on != "true" || parts.HandsOff(ctx, db) {
		return
	}
	m.mu.Lock()
	wait := m.now().Sub(m.adoptedAt) < adoptEvery
	if !wait {
		m.adoptedAt = m.now()
	}
	m.mu.Unlock()
	if wait {
		return
	}
	rs, err := db.QueryContext(ctx, adoptOutsideSQL)
	if err != nil {
		log.Printf("downloads: looking for outside torrents to import: %v", err)
		return
	}
	var links []outsideLink
	for rs.Next() {
		var l outsideLink
		if rs.Scan(&l.downloader, &l.hash) == nil {
			links = append(links, l)
		}
	}
	rs.Close()
	if len(links) == 0 {
		return
	}
	left, err := readHidden(ctx, db)
	if err != nil {
		log.Printf("downloads: looking for outside torrents to import: %v", err)
		return
	}
	taken := 0
	views := map[int64]SyncView{}
	for _, l := range links {
		if taken >= adoptMax || ctx.Err() != nil {
			return
		}
		if left[clientKey{l.downloader, strings.ToLower(l.hash)}] {
			continue // the person left it there: not HolyArrs' to take in
		}
		var dr domain.Downloader
		if database.Get(ctx, db, "downloaders", l.downloader, &dr) != nil || dr.Removed || dr.State == "disabled" || dr.Protocol != "torrent" {
			continue
		}
		v, ok := views[dr.ID]
		if !ok {
			v = m.Sync.View(dr.ID)
			views[dr.ID] = v
		}
		j, ok := v.Items[l.hash]
		if !v.Fresh || !ok || !finishedOwn(dr, j) {
			continue
		}
		if m.adoptTorrent(ctx, dr, l.hash) {
			taken++
		}
	}
}

// finishedOwn reports whether j has finished in a category named for HolyArrs.
// A Downloader with no category names none, so its torrents are left alone.
func finishedOwn(dr domain.Downloader, j Job) bool {
	return j.State == StateFinished && j.Category != "" && hasCategory(dr.Categories(), j.Category)
}

func (m *Manager) adoptTorrent(ctx context.Context, dr domain.Downloader, hash string) bool {
	e, err := m.engine(ctx, dr)
	if err != nil {
		return false
	}
	j, err := e.Get(ctx, hash)
	if err != nil || !finishedOwn(dr, j) {
		return false
	}
	if len(j.Files) == 0 {
		j.SavePath, j.Files = readFinished(j, dr.PathMap, mapLocal(m.SavePath, dr.PathMap))
	}
	if len(j.Files) == 0 {
		return false // asked again on a later pass
	}
	now := m.now()
	d := domain.Download{DownloaderID: dr.ID, Category: j.Category, ExternalID: hash, State: "finished", Progress: 1, SavePath: j.SavePath,
		StartedBy: domain.System, StartedAt: &now, FinishedAt: &now, ProgressAt: &now}
	if d.SavePath == "" {
		d.SavePath = m.SavePath
	}
	for _, f := range j.Files {
		d.FilesSeen = append(d.FilesSeen, domain.SeenFile{Name: f.Name, Size: f.Size, Progress: f.Progress, Priority: f.Priority})
	}
	err = m.Store.Write(ctx, func(tx *sql.Tx) error {
		d.ID, d.SlotIDs = 0, nil
		var n int
		var slotsJSON, name, kind string
		var titleID int64
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM downloads WHERE lower(external_id) = lower(?)", hash).Scan(&n); err != nil || n > 0 {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT l.slot_ids, l.name, l.title_id, t.kind FROM client_links l JOIN titles t ON t.id = l.title_id
			WHERE l.downloader_id = ? AND lower(l.hash) = lower(?) AND l.state = 'linked'`, dr.ID, hash).Scan(&slotsJSON, &name, &titleID, &kind); err != nil {
			return err
		}
		var linked []int64
		if err := json.Unmarshal([]byte(slotsJSON), &linked); err != nil {
			return err
		}
		// Episodes listed since the match count too: read what the name covers now.
		linked = append(linked, coveredSlots(ctx, tx, titleID, kind, guessOf(name, j.Category))...)
		seen := map[int64]bool{}
		for _, sid := range linked {
			if seen[sid] {
				continue
			}
			seen[sid] = true
			var id int64
			err := tx.QueryRowContext(ctx, "SELECT s.id FROM slots s WHERE s.id = ? AND "+emptySlot, sid).Scan(&id)
			if err == sql.ErrNoRows || err == nil && mediafiles.SlotStandIn(ctx, tx, sid) {
				continue
			}
			if err != nil {
				return err
			}
			d.SlotIDs = append(d.SlotIDs, sid)
		}
		if len(d.SlotIDs) == 0 {
			return nil
		}
		if _, err := database.Insert(tx, "downloads", &d, domain.System); err != nil {
			return err
		}
		for _, sid := range d.SlotIDs {
			for _, to := range []mediafiles.SlotState{mediafiles.SlotSearching, mediafiles.SlotChosen, mediafiles.SlotDownloading} {
				if err := mediafiles.MoveSlotTx(tx, sid, to, outsideWhy, domain.System); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "UPDATE slots SET active_download_id = ? WHERE id = ?", d.ID, sid); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("downloads: taking in an outside torrent %s: %v", strings.ToLower(hash)[:min(8, len(hash))], err)
		return false
	}
	if d.ID == 0 {
		return false
	}
	m.publish("download", d)
	for _, sid := range d.SlotIDs {
		m.publish("slot", map[string]any{"id": sid, "state": mediafiles.SlotDownloading})
	}
	m.stateMoved(ctx, &d)
	return true
}

// coveredSlots is the main Version's Slots of a show the name covers today;
// none for a movie (its link already names its one Slot).
func coveredSlots(ctx context.Context, tx *sql.Tx, titleID int64, kind string, g guess) []int64 {
	if kind != "show" || g.kind != "show" {
		return nil
	}
	rs, err := tx.QueryContext(ctx, `SELECT s.id, COALESCE(json_extract(i.numbers, '$.season'), 0), COALESCE(json_extract(i.numbers, '$.episode'), 0)
		FROM slots s JOIN items i ON i.id = s.item_id JOIN versions v ON v.id = s.version_id
		WHERE i.title_id = ? AND v.is_main = 1 AND i.dropped_at IS NULL ORDER BY 2, 3`, titleID)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var ids []int64
	for rs.Next() {
		var id int64
		var se, ep int
		if rs.Scan(&id, &se, &ep) == nil && coversEpisode(g, se, ep) {
			ids = append(ids, id)
		}
	}
	return ids
}
