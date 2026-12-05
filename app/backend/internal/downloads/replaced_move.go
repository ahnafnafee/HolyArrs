package downloads

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// MoveReplaced moves the torrent that gave a replaced Library file to its
// Downloader's category for replaced torrents, once. root is the Library
// folder and rel the file's path in it before it was replaced. The torrent is
// the one whose import placed a file at that path; a file renamed since, or
// one HolyArrs found rather than imported, has none and nothing moves. A
// torrent that still gives another Library file (a season pack with episodes
// not yet replaced) stays until its last file is replaced. As after import,
// nothing moves on a read-only, paused or removed Downloader, and a torrent
// its owner put in another category keeps it.
func (m *Manager) MoveReplaced(ctx context.Context, root, rel string) {
	if root == "" || rel == "" {
		return
	}
	old := filepath.Join(root, filepath.FromSlash(rel))
	_, dlID, err := m.placedAt(ctx, old)
	if err != nil || dlID == 0 {
		return
	}
	var d domain.Download
	if database.Get(ctx, m.Store.Read(), "downloads", dlID, &d) != nil || d.ExternalID == "" {
		return
	}
	if moved, err := m.replacedMoved(ctx, d.ID); err != nil || moved {
		return
	}
	var dr domain.Downloader
	if database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr) != nil {
		return
	}
	cat := dr.CategoryAfterReplace
	if cat == "" || dr.Protocol != "torrent" || dr.Removed || dr.State == "disabled" || readOnlyFor(dr) {
		return
	}
	if serving, err := m.stillGives(ctx, d.ID, root, old); err != nil || serving {
		return
	}
	err = m.ControlEngine(ctx, dr, func(e Engine) error {
		mv, ok := e.(Mover)
		if !ok {
			return ErrNotSupported
		}
		if j, err := e.Get(ctx, d.ExternalID); err == nil && !ownCategory(dr.Categories(), j.Category) {
			return outsideKept
		}
		return mv.SetCategory(ctx, d.ExternalID, cat)
	})
	switch {
	case errors.Is(err, outsideKept), errors.Is(err, ErrNotFound):
		_ = m.markReplacedMoved(ctx, d.ID)
	case err == nil:
		if m.markReplacedMoved(ctx, d.ID) == nil {
			m.event(ctx, &d, "download_changed", "Moved to "+cat+" after its file was replaced")
		}
	default:
		m.event(ctx, &d, "download_not_moved", fmt.Sprintf("Could not move the replaced download to %s in %s: %v; HolyArrs tries again on the next upgrade", cat, dr.Name, firstLine(err.Error())))
	}
}

// placedAt returns the newest import that placed a file at path, and its download.
func (m *Manager) placedAt(ctx context.Context, path string) (importID, downloadID int64, err error) {
	return mediafiles.ImportPlacedAt(ctx, m.Store.Read(), path)
}

// stillGives reports whether download id still gives a present Library file
// other than skip: a path one of its imports placed that no later import
// placed again, holding a present file. A path outside root cannot be
// checked and counts as given, so nothing moves too early.
func (m *Manager) stillGives(ctx context.Context, id int64, root, skip string) (bool, error) {
	paths, err := mediafiles.ImportTargets(ctx, m.Store.Read(), id)
	if err != nil {
		return false, err
	}
	for _, p := range paths {
		if filepath.Clean(filepath.FromSlash(p)) == filepath.Clean(skip) {
			continue
		}
		if _, by, err := m.placedAt(ctx, p); err != nil || by != id {
			if err != nil {
				return false, err
			}
			continue // placed again by a later download: replaced
		}
		rel, err := filepath.Rel(root, filepath.FromSlash(p))
		if err != nil || strings.HasPrefix(filepath.ToSlash(rel), "..") {
			return true, nil
		}
		if present, err := mediafiles.PresentFileAt(ctx, m.Store.Read(), filepath.ToSlash(rel)); err != nil || present {
			return present, err
		}
	}
	return false, nil
}
