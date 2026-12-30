package downloads

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// rowBusy holds for a Download row still in the Downloader's hands or waiting on
// a removal from it. A row that is not busy and that no Slot still follows is
// over, so it may start afresh when the same id comes back. A refused torrent
// left to seed (removal_pending 3, removalAfterSeeding) is over too: sent
// again, it starts afresh and updateReused drops that mark.
const rowBusy = `state IN (` + activeStates + `) OR removal_pending IS NOT NULL AND removal_pending != 3`

// sendSkip lists the ids on a Downloader that belong to other Download rows, so
// a send never takes them for this Release and Slot. A failed or vanished job
// must not come back by name, but a torrent is known by its hash: one whose row
// is over may be sent again, and that row then starts afresh.
func sendSkip(ctx context.Context, db database.Lister, downloaderID, releaseID, slotID int64, torrent bool) (map[string]bool, error) {
	followed := map[int64]bool{}
	if torrent {
		var err error
		if followed, err = mediafiles.FollowedDownloads(ctx, db); err != nil {
			return nil, err
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT id, external_id, `+rowBusy+` FROM downloads WHERE downloader_id = ? AND NOT (release_id IS ?
		AND state IN (`+activeStates+`, 'finished') AND EXISTS (SELECT 1 FROM json_each(slot_ids) WHERE value = ?))`, downloaderID, releaseID, slotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	skip := map[string]bool{}
	for rows.Next() {
		var id int64
		var ext string
		var inUse bool
		if rows.Scan(&id, &ext, &inUse) != nil || torrent && !inUse && !followed[id] {
			continue
		}
		skip[ext] = true
	}
	return skip, rows.Err()
}

// liveElsewhere says whether one of these other episodes has the torrent in
// another Downloader and it is not over yet. The Slot's own old Download does
// not count.
func liveElsewhere(ctx context.Context, db database.Lister, downloaderID, slotID int64, episodes []int64, hash string) (bool, error) {
	followed, err := mediafiles.FollowedDownloads(ctx, db)
	if err != nil {
		return false, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, `+rowBusy+` FROM downloads WHERE external_id = ? COLLATE NOCASE AND downloader_id <> ?
		AND downloader_id IN (SELECT id FROM downloaders WHERE protocol = 'torrent' AND removed = 0 AND state != 'disabled')
		AND NOT EXISTS (SELECT 1 FROM json_each(slot_ids) WHERE value = ?)
		AND EXISTS (SELECT 1 FROM json_each(slot_ids) WHERE value IN (SELECT value FROM json_each(?)))`, hash, downloaderID, slotID, jsonIDs(episodes))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	live := false
	for rows.Next() {
		var id int64
		var inUse bool
		if err := rows.Scan(&id, &inUse); err != nil {
			return false, err
		}
		live = live || inUse || followed[id]
	}
	return live, rows.Err()
}

// heldBy finds the Download row that already holds an id on a Downloader (0
// when none does) and whether it is still in use, so it may not start afresh.
func heldBy(ctx context.Context, tx *sql.Tx, downloaderID int64, externalID string) (id int64, inUse bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id, `+rowBusy+` FROM downloads WHERE downloader_id = ? AND external_id = ?`, downloaderID, externalID).Scan(&id, &inUse)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil || inUse {
		return id, inUse, err
	}
	followed, err := mediafiles.FollowedDownloads(ctx, tx)
	return id, followed[id], err
}

// The same qBittorrent instance can have several Downloader entries. Another
// live row for either hash is enough to leave this torrent alone.
func exclusiveRetry(ctx context.Context, db database.Lister, old, next int64, j Job) bool {
	followed, err := mediafiles.FollowedDownloads(ctx, db)
	if err != nil || followed[old] || !followed[next] {
		return false
	}
	rows, err := db.QueryContext(ctx, `SELECT id, `+rowBusy+` FROM downloads WHERE id <> ?
        AND external_id <> '' AND external_id COLLATE NOCASE IN (?, ?)`, old, j.ID, j.AltID)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var busy bool
		if rows.Scan(&id, &busy) != nil || busy || followed[id] {
			return false
		}
	}
	return rows.Err() == nil
}

// A previous pause could be the owner's. If a later search picks that same
// torrent, ask instead of restarting it or waiting indefinitely.
var errPausedRetry = errors.New("this earlier torrent is still paused in qBittorrent. Resume it there and try again, or choose another Release")

func (m *Manager) pausedRetry(ctx context.Context, dr domain.Downloader, rel domain.Release, slotID int64, j Job) error {
	if dr.Adapter != "qbittorrent" || (j.Detail != "stoppedDL" && j.Detail != "pausedDL") {
		return nil
	}
	// Two Downloader entries can address the same torrent under different categories.
	rows, err := m.Store.Read().QueryContext(ctx, `SELECT d.id, d.adapter, d.url, coalesce(x.state_reason,'')
        FROM downloads x JOIN downloaders d ON d.id=x.downloader_id
        WHERE x.external_id COLLATE NOCASE IN (?,?) AND x.external_id<>'' AND x.state='failed'
        AND EXISTS (SELECT 1 FROM json_each(x.slot_ids) WHERE value=?)`, j.ID, j.AltID, slotID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var prior domain.Downloader
		var reason string
		if err := rows.Scan(&prior.ID, &prior.Adapter, &prior.URL, &reason); err != nil {
			return err
		}
		if (prior.ID == dr.ID || domain.SameClient(prior, dr)) &&
			(strings.HasPrefix(reason, StallPrefix) || strings.HasPrefix(reason, metadataTimeout)) {
			return errPausedRetry
		}
	}
	return rows.Err()
}

// The attempt must stay pending if we cannot save the decision, including
// when a background check is the caller after a restart.
type pausedAttempt struct{ id int64 }

func (*pausedAttempt) Error() string { return errPausedRetry.Error() }
func (*pausedAttempt) Unwrap() error { return errPausedRetry }

func (m *Manager) grabDecision(ctx context.Context, slotID, releaseID int64, reason error, by domain.Actor) error {
	var attempt *pausedAttempt
	var err error
	if errors.As(reason, &attempt) {
		var ids []int64
		ids, err = m.savePausedDecision(ctx, slotID, releaseID, attempt.id, by)
		for _, id := range ids {
			if id != slotID && err == nil {
				m.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotNeedsADecision, "reason": reason.Error(), "not_sent": true})
			}
		}
	} else {
		err = mediafiles.MoveSlot(ctx, m.Store, slotID, mediafiles.SlotNeedsADecision, reason.Error(), by)
	}
	if err != nil {
		return err
	}
	m.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotNeedsADecision, "reason": reason.Error(), "not_sent": true})
	m.freeOthers(ctx, slotID, releaseID, strings.TrimPrefix(reason.Error(), "not sent: "), by)
	return nil
}

func (m *Manager) savePausedDecision(ctx context.Context, slotID, releaseID, attemptID int64, by domain.Actor) ([]int64, error) {
	var ids []int64
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		var sl mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", slotID, &sl); err != nil {
			return err
		}
		if sl.State != mediafiles.SlotChosen || sl.ChosenReleaseID == nil || *sl.ChosenReleaseID != releaseID {
			return ErrNotActive
		}
		a, err := unfinishedAttempt(ctx, tx, releaseID, slotID)
		if err != nil {
			return err
		}
		if a == nil || a.ID != attemptID || a.State != "pending" {
			return ErrAttemptStopped
		}
		if err := m.resolveAttemptTx(ctx, tx, attemptID); err != nil {
			return err
		}
		// A pack is one torrent for all its Slots: the others chosen for this
		// same Release wait with it, or they would sit in chosen for good.
		ids = []int64{slotID}
		rows, err := tx.QueryContext(ctx, `SELECT json_extract(j.value, '$.id'), json_extract(j.value, '$.created_at')
			FROM downloader_attempts a, json_each(a.slot_snapshots) j WHERE a.id = ?`, attemptID)
		if err != nil {
			return err
		}
		type snap struct {
			id      int64
			created any
		}
		var snaps []snap
		for rows.Next() {
			var s snap
			if err := rows.Scan(&s.id, &s.created); err != nil {
				rows.Close()
				return err
			}
			snaps = append(snaps, s)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, s := range snaps {
			if s.id != slotID && mediafiles.ChosenForRelease(ctx, tx, s.id, releaseID, s.created) {
				ids = append(ids, s.id)
			}
		}
		for _, id := range ids {
			if err := mediafiles.ClearSlotDownloadTx(tx, id); err != nil {
				return err
			}
			if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotNeedsADecision, "not sent: "+errPausedRetry.Error(), by); err != nil {
				return err
			}
		}
		return nil
	})
	return ids, err
}
