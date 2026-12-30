package downloads

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ReplacedFile describes a Library file that was replaced by an upgrade.
// Info is captured before the file is moved aside or deleted so torrents
// seeding the same hardlinked inode can still be matched afterward.
type ReplacedFile struct {
	Root    string
	Rel     string
	TitleID int64
	Size    int64
	Info    os.FileInfo
}

// MoveReplaced moves the torrent(s) that gave a replaced Library file to
// their Downloader's category for replaced torrents, once.
func (m *Manager) MoveReplaced(ctx context.Context, root, rel string) {
	if root == "" || rel == "" {
		return
	}
	m.MoveReplacedFiles(ctx, []ReplacedFile{{Root: root, Rel: rel}})
}

// MoveReplacedFiles moves every torrent (primary, cross-seed, or adopted/found)
// that seeded any of files to its Downloader's CategoryAfterReplace, using at
// most one torrent-list call per eligible Downloader for the whole batch.
func (m *Manager) MoveReplacedFiles(ctx context.Context, files []ReplacedFile) {
	var valid []ReplacedFile
	for _, f := range files {
		if f.Root == "" || f.Rel == "" {
			continue
		}
		if f.Size == 0 && f.Info != nil {
			f.Size = f.Info.Size()
		}
		valid = append(valid, f)
	}
	if len(valid) == 0 {
		return
	}

	// Track primary downloads discovered via import history, grouped by download id
	// so multi-file upgrades (season packs, albums) skip all replaced paths together.
	type primaryGroup struct {
		dl    domain.Download
		dr    domain.Downloader
		root  string
		skips map[string]bool
	}
	primaries := map[int64]*primaryGroup{}
	var primaryOrder []int64
	for _, f := range valid {
		old := filepath.Join(f.Root, filepath.FromSlash(f.Rel))
		_, dlID, err := m.placedAt(ctx, old)
		if err != nil || dlID == 0 {
			continue
		}
		g := primaries[dlID]
		if g == nil {
			var d domain.Download
			if database.Get(ctx, m.Store.Read(), "downloads", dlID, &d) != nil || d.ExternalID == "" {
				continue
			}
			var dr domain.Downloader
			if database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr) != nil {
				continue
			}
			g = &primaryGroup{dl: d, dr: dr, root: f.Root, skips: map[string]bool{}}
			primaries[dlID] = g
			primaryOrder = append(primaryOrder, dlID)
		}
		g.skips[filepath.Clean(old)] = true
	}

	// primaryReady holds primary download hashes eligible to move (and whose
	// cross-seeds may also move); primaryBlocked holds hashes still serving
	// another Library file (whose cross-seeds must stay put).
	primaryReady := map[int64]map[string]bool{}
	primaryBlocked := map[int64]map[string]bool{}
	alreadyHandled := map[int64]map[string]bool{}
	left, err := readHidden(ctx, m.Store.Read())
	if err != nil {
		return // which ones were left there is not known: better not moved than wrongly
	}

	for _, dlID := range primaryOrder {
		g := primaries[dlID]
		dr := g.dr
		cat := dr.CategoryAfterReplace
		if cat == "" || dr.Protocol != "torrent" || dr.Removed || dr.State == "disabled" || readOnlyFor(dr) {
			continue
		}
		hash := strings.ToLower(g.dl.ExternalID)
		serving, err := m.stillGivesAny(ctx, g.dl.ID, g.root, g.skips)
		if err != nil || serving || m.episodesWaiting(ctx, g.dl) {
			if primaryBlocked[dr.ID] == nil {
				primaryBlocked[dr.ID] = map[string]bool{}
			}
			primaryBlocked[dr.ID][hash] = true
			continue
		}
		if primaryReady[dr.ID] == nil {
			primaryReady[dr.ID] = map[string]bool{}
		}
		primaryReady[dr.ID][hash] = true

		// Its cross-seeds may move; a torrent the person left there stays.
		if moved, err := m.replacedMoved(ctx, g.dl.ID); err != nil || moved || left[clientKey{dr.ID, hash}] {
			if alreadyHandled[dr.ID] == nil {
				alreadyHandled[dr.ID] = map[string]bool{}
			}
			alreadyHandled[dr.ID][hash] = true
			continue
		}
		err = m.ControlEngine(ctx, dr, func(e Engine) error {
			mv, ok := e.(Mover)
			if !ok {
				return ErrNotSupported
			}
			if j, err := e.Get(ctx, g.dl.ExternalID); err == nil && !replaceableCategory(dr, j.Category) {
				return outsideKept
			}
			return mv.SetCategory(ctx, g.dl.ExternalID, cat)
		})
		if alreadyHandled[dr.ID] == nil {
			alreadyHandled[dr.ID] = map[string]bool{}
		}
		alreadyHandled[dr.ID][hash] = true
		switch {
		case errors.Is(err, outsideKept), errors.Is(err, ErrNotFound):
			_ = m.markReplacedMoved(ctx, g.dl.ID)
		case err == nil:
			if m.markReplacedMoved(ctx, g.dl.ID) == nil {
				m.event(ctx, &g.dl, "download_changed", "Moved to "+cat+" after its file was replaced")
			}
		default:
			m.event(ctx, &g.dl, "download_not_moved", fmt.Sprintf("Could not move the replaced download to %s in %s: %v; HolyArrs tries again on the next upgrade", cat, dr.Name, firstLine(err.Error())))
		}
	}

	// Second pass: find cross-seeds and torrents for adopted/migrated files on
	// every eligible torrent Downloader using one List() call per Downloader.
	drs, err := m.replaceDownloaders(ctx)
	if err != nil || len(drs) == 0 {
		return
	}
	for _, dr := range drs {
		if readOnlyFor(dr) {
			continue
		}
		handled := map[string]bool{}
		maps.Copy(handled, alreadyHandled[dr.ID])
		for k := range left {
			if k.downloader == dr.ID {
				handled[k.hash] = true
			}
		}
		m.moveExtraReplaced(ctx, dr, valid, primaryReady[dr.ID], primaryBlocked[dr.ID], handled)
	}
}

// placedAt returns the newest import that placed a file at path, and its download.
func (m *Manager) placedAt(ctx context.Context, path string) (importID, downloadID int64, err error) {
	return mediafiles.ImportPlacedAt(ctx, m.Store.Read(), path)
}

// stillGives reports whether download id still gives a present Library file
// other than skip.
func (m *Manager) stillGives(ctx context.Context, id int64, root, skip string) (bool, error) {
	return m.stillGivesAny(ctx, id, root, map[string]bool{filepath.Clean(filepath.FromSlash(skip)): true})
}

// stillGivesAny reports whether download id still gives a present Library file
// outside skips: a path one of its imports placed that no later import placed
// again, holding a present file. A path outside root cannot be checked and
// counts as given, so nothing moves too early.
func (m *Manager) stillGivesAny(ctx context.Context, id int64, root string, skips map[string]bool) (bool, error) {
	paths, err := mediafiles.ImportTargets(ctx, m.Store.Read(), id)
	if err != nil {
		return false, err
	}
	for _, p := range paths {
		if skips[filepath.Clean(filepath.FromSlash(p))] {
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
