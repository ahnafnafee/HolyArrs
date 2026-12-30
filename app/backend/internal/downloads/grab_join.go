package downloads

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// fileListGrace is how long a new torrent may take to list its files before the
// episodes that wait to join it look for another Release.
var fileListGrace = 5 * time.Minute

// handleTaken settles a grab Job whose torrent another Download holds: the
// episode joins that Download, waits for its file list, or is searched again.
func (m *Manager) handleTaken(ctx context.Context, r *jobs.Run, relID int64, err error) bool {
	hash, ok := takenHash(err)
	if !ok {
		return false
	}
	slotID := r.Job.Subject.ID
	if d, wait := m.shared(ctx, append(m.alsoChosen(ctx, slotID, relID), slotID), hash); d != nil && wait {
		// Kept now, so a listing without a hash is not read from its Indexer each time.
		_ = m.Store.Write(ctx, func(tx *sql.Tx) error { return sources.LearnInfoHashTx(tx, relID, hash) })
		r.RunAgain(15 * time.Second)
		return true
	}
	if !m.endTaken(ctx, slotID, relID, err, domain.Actor{Kind: "job", ID: r.Job.ID}) {
		return false
	}
	r.SetResult(map[string]any{"not_sent": err.Error()})
	return true
}

// SharesTorrent says these episodes can join the running Download of a torrent,
// or may once it lists its files, so a search may choose that torrent for them.
func (m *Manager) SharesTorrent(ctx context.Context, slotIDs []int64, hash string) bool {
	d, _ := m.shared(ctx, slotIDs, hash)
	return d != nil
}

// shared finds the running Download of a torrent that holds a file for each of
// these episodes of its Version. wait says its files are not listed yet. An
// episode that has a file never joins, so nothing is replaced this way.
func (m *Manager) shared(ctx context.Context, slotIDs []int64, hash string) (d *domain.Download, wait bool) {
	db := m.Store.Read()
	all, err := runningOf(ctx, db, hash)
	if err != nil || len(slotIDs) == 0 {
		return nil, false
	}
	for _, id := range slotIDs {
		var sl mediafiles.Slot
		if database.Get(ctx, db, "slots", id, &sl) != nil || sl.FileID != nil {
			return nil, false
		}
		if kind, err := mediafiles.SlotKind(ctx, db, id); err != nil || kind != "show" {
			return nil, false
		}
	}
	for _, d := range all {
		others, err := mediafiles.OtherVersionSlots(ctx, db, slotIDs[0])
		others = append(others, slotIDs[0])
		apart := func(id int64) bool { return !slices.Contains(others, id) }
		if err != nil || d.PackFiles != nil || len(d.SlotIDs) == 0 || slices.ContainsFunc(d.SlotIDs, apart) || slices.ContainsFunc(slotIDs, apart) {
			continue
		}
		var rel domain.Release
		if database.Get(ctx, db, "releases", *d.ReleaseID, &rel) != nil ||
			slices.ContainsFunc(slotIDs, func(id int64) bool { return sources.TurnedDownFor(rel, id) }) {
			continue
		}
		if len(d.FilesSeen) == 0 {
			if m.now().Sub(lastMoved(d)) < fileListGrace {
				return &d, true
			}
			continue
		}
		if m.holds(ctx, d, slotIDs) {
			return &d, false
		}
	}
	return nil, false
}

// holds says the Download's torrent has a file that is being fetched for each
// of these episodes, known by the file's own numbers.
func (m *Manager) holds(ctx context.Context, d domain.Download, slotIDs []int64) bool {
	var dr domain.Downloader
	if database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr) != nil {
		return false
	}
	files := make([]TorrentFile, len(d.FilesSeen))
	for i, f := range d.FilesSeen {
		files[i].Name, files[i].Size = f.Name, f.Size
	}
	want := d
	want.SlotIDs = slotIDs
	pack, err := m.buildPack(ctx, want, files)
	if err != nil {
		return false
	}
	have := map[int64]bool{}
	for _, f := range pack {
		if !importer.FileSwitchedOff(d, dr, d.FilesSeen[f.I]) {
			for _, id := range f.Slots {
				have[id] = true
			}
		}
	}
	return !slices.ContainsFunc(slotIDs, func(id int64) bool { return !have[id] })
}

// joinShared gives the episodes this Release was chosen for to the Download
// that is already fetching its torrent, so the pack is fetched once and
// imported for all of them. Everything is read again in the write: it joins
// all of them or none.
func (m *Manager) joinShared(ctx context.Context, slotID, relID int64, hash string, by domain.Actor) bool {
	ids := append([]int64{slotID}, m.alsoChosen(ctx, slotID, relID)...)
	d, wait := m.shared(ctx, ids, hash)
	if d == nil || wait {
		return false
	}
	joined, before := false, map[int64]*int64{}
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		joined = false
		var cur domain.Download
		if err := database.Get(ctx, tx, "downloads", d.ID, &cur); err != nil {
			return err
		}
		if !slices.Contains([]string{"sent", "queued", "downloading"}, cur.State) || cur.PackFiles != nil || cur.ReleaseID == nil || *cur.ReleaseID != *d.ReleaseID || !strings.EqualFold(cur.ExternalID, hash) {
			return nil
		}
		if leaving, err := beingRemoved(ctx, tx, d.ID); err != nil || leaving {
			return err
		}
		slots := make([]mediafiles.Slot, len(ids))
		for i, id := range ids {
			if err := database.Get(ctx, tx, "slots", id, &slots[i]); err != nil {
				return err
			}
			if sl := slots[i]; sl.State != mediafiles.SlotChosen || sl.ChosenReleaseID == nil || *sl.ChosenReleaseID != relID || sl.FileID != nil {
				return nil
			}
		}
		for _, sl := range slots {
			before[sl.ID] = sl.ActiveDownloadID
			if err := mediafiles.FollowDownloadTx(tx, sl.ID, *cur.ReleaseID, cur.ID); err != nil {
				return err
			}
			if err := mediafiles.MoveSlotTx(tx, sl.ID, mediafiles.SlotDownloading, "the download also holds this episode", by); err != nil {
				return err
			}
			if !slices.Contains(cur.SlotIDs, sl.ID) {
				cur.SlotIDs = append(cur.SlotIDs, sl.ID)
			}
		}
		if err := saveSlotIDsTx(tx, cur.ID, cur.SlotIDs); err != nil {
			return err
		}
		// The Release answers for them now: turned down, it is for them too.
		if err := sources.AlsoMatchesTx(tx, *cur.ReleaseID, ids, hash); err != nil {
			return err
		}
		*d, joined = cur, true
		return m.passOverTx(ctx, tx, relID, by)
	})
	if err != nil || !joined {
		return false
	}
	var dr domain.Downloader
	known := database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr) == nil
	for _, id := range ids {
		if known {
			m.pauseSupersededTorrent(ctx, dr, before[id], *d)
		}
		m.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotDownloading})
	}
	m.publish("download", *d)
	return true
}
