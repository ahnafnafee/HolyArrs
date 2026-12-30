package downloads

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// runningOf lists the Downloads of a torrent that other episodes may join. One
// that is stalled or paused would only hold them back from another Release.
func runningOf(ctx context.Context, db database.Lister, hash string) ([]domain.Download, error) {
	return database.Select[domain.Download](ctx, db, "downloads", `external_id = ? COLLATE NOCASE AND release_id IS NOT NULL
		AND state IN ('sent', 'queued', 'downloading') AND removal_pending IS NULL ORDER BY id`, hash)
}

// beingRemoved says a Download is about to be taken out of its Downloader.
func beingRemoved(ctx context.Context, tx *sql.Tx, id int64) (yes bool, err error) {
	err = tx.QueryRowContext(ctx, "SELECT removal_pending IS NOT NULL FROM downloads WHERE id = ?", id).Scan(&yes)
	return yes, err
}

func saveSlotIDsTx(tx *sql.Tx, id int64, slotIDs []int64) error {
	_, err := tx.Exec("UPDATE downloads SET slot_ids = ? WHERE id = ?", jsonIDs(slotIDs), id)
	return err
}

// addStallsTx counts a stall for the Release a Download came from, and for the
// joined episodes' own listings of that torrent: each would send it again.
func (m *Manager) addStallsTx(tx *sql.Tx, rel domain.Release, d domain.Download) (int, error) {
	if len(d.SlotIDs) > 1 && rel.InfoHash != nil {
		names, err := sources.OtherListingsTx(tx, *rel.InfoHash, rel.Name, d.SlotIDs)
		if err != nil {
			return 0, err
		}
		for _, name := range names {
			if _, err := mediafiles.AddStallTx(tx, name, m.now()); err != nil {
				return 0, err
			}
		}
	}
	return mediafiles.AddStallTx(tx, rel.Name, m.now())
}

// asStoredTx gives the state a Download has now, and puts the episodes it has
// now on d: one may have joined since d was read, and must end with the rest.
func asStoredTx(tx *sql.Tx, d *domain.Download) (state string, err error) {
	var ids string
	if err = tx.QueryRow("SELECT state, slot_ids FROM downloads WHERE id = ?", d.ID).Scan(&state, &ids); err == nil {
		err = json.Unmarshal([]byte(ids), &d.SlotIDs)
	}
	return state, err
}
