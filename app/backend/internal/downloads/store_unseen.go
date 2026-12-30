package downloads

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// goneReason is why a download its Downloader does not have is over. A torrent
// HolyArrs never saw there is not called removed.
func (m *Manager) goneReason(ctx context.Context, dr domain.Downloader, d domain.Download) string {
	if dr.Adapter == "qbittorrent" && m.neverSeen(ctx, d) {
		return NeverSeenReason(dr.Name)
	}
	return VanishedReason(dr.Name)
}

// NeverSeenReason is the reason of a download qBittorrent said yes to and
// HolyArrs never saw there.
func NeverSeenReason(downloader string) string {
	if downloader == "" {
		downloader = "the Downloader"
	}
	return "never seen in " + downloader + " after it was sent; its own log may say why"
}

// neverSeen reports whether HolyArrs has not seen a download in qBittorrent
// since it was sent. qBittorrent answers yes to a link before it fetches it, and
// gives no id, so its yes does not mean it has the torrent. The other built-in
// clients give the id of the job they took, or are asked for it after the add. A
// download a sync finds leaves "sent"; the background reader can also have seen
// one between two syncs.
func (m *Manager) neverSeen(ctx context.Context, d domain.Download) bool {
	if d.State != "sent" {
		return false
	}
	if d.PackFiles != nil && len(d.PackFiles) == 0 && !(m.storeOn() && m.Sync.View(d.DownloaderID).Fresh) {
		// A season pack stays "sent" until its files are known, also while it is
		// listed. Only the reader's record tells the two apart, so without the reader
		// the pack may have been there.
		return false
	}
	// A hybrid torrent is recorded under its v2 hash, with the v1 hash as AltID.
	var seen bool
	err := m.Store.Read().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM dl_items WHERE downloader_id = ? AND last_change_at >= ?
		AND (lower(key) = lower(?) OR lower(json_extract(data, '$.AltID')) = lower(?)))`,
		d.DownloaderID, database.FormatTime(lastMoved(d)), d.ExternalID, d.ExternalID).Scan(&seen)
	return err == nil && !seen
}
