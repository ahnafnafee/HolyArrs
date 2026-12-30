package downloads

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// savedCategories gives d the categories its saved row has now. The caller's
// copy may be older, and a send puts the Version's own category in Category.
func (m *Manager) savedCategories(ctx context.Context, d domain.Downloader) (domain.Downloader, error) {
	if m.Store == nil {
		return d, nil
	}
	var now domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", d.ID, &now); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return d, nil // not saved
		}
		return d, err
	}
	d.Category, d.VersionCategories = now.Category, now.VersionCategories
	d.CategoryMovies, d.CategoryShows, d.CategoryMusic = now.CategoryMovies, now.CategoryShows, now.CategoryMusic
	d.CategoryAfterImport, d.CategoryAfterReplace = now.CategoryAfterImport, now.CategoryAfterReplace
	d.CategoryAfterImportMovies, d.CategoryAfterImportShows, d.CategoryAfterImportMusic = now.CategoryAfterImportMovies, now.CategoryAfterImportShows, now.CategoryAfterImportMusic
	return d, nil
}

// madeFor reports whether the cached engine of d was made with the categories
// d has now. A Version's new category makes the engine again, so it counts
// without a restart, and one typed by mistake and put back does not stay. The caller holds m.mu.
func (m *Manager) madeFor(d domain.Downloader) bool {
	made, now := m.builtWith[d.ID], d.Categories()
	return len(made) == len(now) && !slices.ContainsFunc(now, func(c string) bool { return !hasCategory(made, c) })
}

// sentWith returns a look-up of the category HolyArrs sent one torrent of
// Downloader id with, "" for a torrent that is not ours. The Downloader's own
// list drops an old name once its last Download failed or was removed, while
// that torrent can still wait for its removal. Only that exact torrent counts
// then, never everything in a category we once used.
func (m *Manager) sentWith(id int64) func(ctx context.Context, external string) string {
	return func(ctx context.Context, external string) string {
		if m.Store == nil {
			return ""
		}
		var c string
		if err := m.Store.Read().QueryRowContext(ctx, `SELECT category FROM downloads
			WHERE downloader_id = ? AND lower(external_id) = lower(?) AND category != ''
			AND (state NOT IN ('cleaned', 'vanished') OR removal_pending IS NOT NULL) ORDER BY id DESC LIMIT 1`, id, external).Scan(&c); err != nil {
			return "" // not known to be ours, so it stays refused
		}
		return c
	}
}

// letGo forgets the category of a failed Download once its Downloader has let
// the torrent go, so the same torrent added there later by another app is not
// taken for ours.
func (m *Manager) letGo(ctx context.Context, downloader int64, external string) {
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET category = '' WHERE downloader_id = ? AND lower(external_id) = lower(?) AND state = 'failed'", downloader, external)
		return err
	})
}

// oursFor lists the categories that make torrent id ours: the Downloader's,
// and the one it was sent with.
func oursFor(ctx context.Context, sentWith func(context.Context, string) string, id, category string, others []string) []string {
	ours := append([]string{category}, others...)
	if sentWith != nil && id != "" {
		if c := sentWith(ctx, id); c != "" {
			ours = append(ours, c)
		}
	}
	return ours
}
