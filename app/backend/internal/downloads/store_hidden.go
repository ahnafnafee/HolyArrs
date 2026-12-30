package downloads

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The hide marks of #2547, kept on dl_items (see hidden_items.go).

// HideItems marks jobs of one Downloader hidden. A job the reader has not
// stored yet gets a bare row; the reader's next write fills it in and keeps
// the mark.
func (m *Manager) HideItems(ctx context.Context, downloaderID int64, keys []string) error {
	at := database.FormatTime(m.now())
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, k := range keys {
			if err := hideItem(tx, downloaderID, k, at); err != nil {
				return err
			}
			// A removal or clear still waiting from an earlier choice ends too.
			if _, err := tx.Exec(`UPDATE downloads SET removal_pending = NULL, removal_retry_at = NULL, removal_tries = 0, removal_refused = '',
				clear_retry_at = NULL, clear_tries = 0, clear_error = '' WHERE downloader_id = ? AND lower(external_id) = lower(?) AND state = 'cleaned'`, downloaderID, k); err != nil {
				return err
			}
		}
		return nil
	})
}

// hideItem marks one job hidden inside a write. The exact key uses the
// table's key; another spelling of it is looked for only when that misses.
// A job not stored yet gets a bare row (data '{}'): the reader's next write
// fills it, load never turns it into a job, and the sweep drops it when the
// Downloader never had the job.
func hideItem(tx *sql.Tx, downloaderID int64, key, at string) error {
	for _, q := range []string{
		"UPDATE dl_items SET hidden_at = ? WHERE downloader_id = ? AND key = ?",
		"UPDATE dl_items SET hidden_at = ? WHERE downloader_id = ? AND lower(key) = lower(?)",
	} {
		res, err := tx.Exec(q, at, downloaderID, key)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	_, err := tx.Exec("INSERT INTO dl_items (downloader_id, key, last_change_at, hidden_at) VALUES (?, ?, ?, ?) ON CONFLICT (downloader_id, key) DO UPDATE SET hidden_at = excluded.hidden_at",
		downloaderID, key, at, at)
	return err
}

// showItem ends the hide mark of one job inside a write.
func showItem(tx *sql.Tx, downloaderID int64, key string) error {
	_, err := tx.Exec("UPDATE dl_items SET hidden_at = NULL WHERE downloader_id = ? AND lower(key) = lower(?) AND hidden_at IS NOT NULL", downloaderID, key)
	return err
}

// jobGone says the Downloader no longer has the job of d: its last read did
// not list it. The row of a job gone for long is swept (goneKeep), so without
// one the last full read decides, unless the job was sent after it.
func (m *Manager) jobGone(ctx context.Context, d domain.Download) bool {
	var goneAt sql.NullString
	err := m.Store.Read().QueryRowContext(ctx, "SELECT gone_at FROM dl_items WHERE downloader_id = ? AND lower(key) = lower(?)", d.DownloaderID, d.ExternalID).Scan(&goneAt)
	if err == nil {
		return goneAt.Valid && (d.StartedAt == nil || goneAt.String > database.FormatTime(*d.StartedAt))
	}
	if !errors.Is(err, sql.ErrNoRows) || m.Sync == nil {
		return false
	}
	v := m.Sync.View(d.DownloaderID)
	if !v.Fresh || !v.Complete || d.StartedAt == nil || !d.StartedAt.Before(v.ReadAt.Add(-time.Minute)) {
		return false
	}
	for id := range v.Items {
		if strings.EqualFold(id, d.ExternalID) {
			return false
		}
	}
	return true
}

// followedJobs lists the jobs of one Downloader HolyArrs has a live download
// for: its row by lower-case job id.
func (m *Manager) followedJobs(ctx context.Context, downloaderID int64) (map[string]int64, error) {
	rows, err := m.Store.Read().QueryContext(ctx, "SELECT id, external_id FROM downloads WHERE downloader_id = ? AND external_id != '' AND state NOT IN ('cleaned', 'vanished')", downloaderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out[strings.ToLower(key)] = id
	}
	return out, rows.Err()
}

// ShowItems ends the hide mark of jobs a person adds again.
func (m *Manager) ShowItems(ctx context.Context, downloaderID int64, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, k := range keys {
			if err := showItem(tx, downloaderID, k); err != nil {
				return err
			}
			// Its ended download hides it no longer either (removedKeepsListing).
			if _, err := tx.Exec("UPDATE downloads SET cleaned_at = ? WHERE downloader_id = ? AND lower(external_id) = lower(?) AND state = 'cleaned' AND removal_pending IS NULL AND clear_retry_at IS NULL",
				database.FormatTime(m.now().Add(-removedKeepsListing)), downloaderID, k); err != nil {
				return err
			}
		}
		return nil
	})
}

// hiddenKeys reads every hidden job for the screen, by Downloader and
// lower-case key; a failed read hides nothing.
func hiddenKeys(ctx context.Context, db *sql.DB) map[clientKey]bool {
	out, err := readHidden(ctx, db)
	if err != nil {
		log.Printf("downloads: reading hidden jobs: %v", err)
	}
	return out
}

// readHidden is hiddenKeys for a caller that must not act when the read fails.
func readHidden(ctx context.Context, db *sql.DB) (map[clientKey]bool, error) {
	out := map[clientKey]bool{}
	rows, err := db.QueryContext(ctx, "SELECT downloader_id, key FROM dl_items WHERE hidden_at IS NOT NULL")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			return out, err
		}
		out[clientKey{id, strings.ToLower(k)}] = true
	}
	return out, rows.Err()
}
