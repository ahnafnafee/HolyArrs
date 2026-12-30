package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ErrAllImported means every Slot of a finished download was already placed
// by an earlier import, one per episode that finished while the rest of the
// torrent was still coming. There is nothing left to place.
var ErrAllImported = errors.New("every episode of the download was already handled while it was downloading")

var (
	errNotFinished = errors.New("not finished")
	errNoneLive    = errors.New("waits for it; nothing to import")
)

// SettingPackEpisodes (group "links") turns on placing a multi-episode
// torrent's episodes one by one as each file completes. Off unless "true".
const SettingPackEpisodes = "pack_episodes"

// earlyQuiet is how long a finished file must be left unwritten before it is
// imported early: qBittorrent counts a piece as done once its check passes,
// which can be a moment before its last blocks are on disk.
var earlyQuiet = time.Minute

// earlyPack reports a download of several episodes that qBittorrent is still
// fetching: its finished episode files may be placed one by one (a season
// pack fetched a few episodes at a time has its own cycle, see packReady).
// The Downloads poll records each file's progress while it runs. A stalled
// download counts too; its Slots are stalled, so nothing is placed until it
// moves again. A path pair that places links waits for the whole torrent: the
// Library would point into files a failed download takes away.
func earlyPack(ctx context.Context, q database.Querier, d domain.Download, dr domain.Downloader) bool {
	return (d.State == "downloading" || d.State == "stalled") && dr.Adapter == "qbittorrent" && dr.Protocol == "torrent" &&
		d.PackFiles == nil && len(d.SlotIDs) > 1 && !domain.HasLinkPair(dr.PathMap) && database.SettingOr(ctx, q, "links", SettingPackEpisodes, "") == "true"
}

// packState says whether a torrent of several episodes is still coming, or done.
func (im *Importer) packState(ctx context.Context, downloadID int64) (coming, done bool) {
	var d domain.Download
	if database.Get(ctx, im.Store.Read(), "downloads", downloadID, &d) != nil || d.PackFiles != nil || len(d.SlotIDs) < 2 {
		return false, false
	}
	return slices.Contains([]string{"sent", "queued", "downloading", "stalled", "paused"}, d.State), d.State == "finished" || d.State == "seeding"
}

// checkOn says whether a plugin would look at a download before it is placed.
func (im *Importer) checkOn() bool {
	return im.Check != nil && (im.CheckOn == nil || im.CheckOn())
}

// onDisk keeps the finished files of an unfinished torrent that are where the
// import reads them. qBittorrent can keep an unfinished torrent in a folder
// for incomplete torrents and move it to its save folder only at the end;
// until then its episodes wait for the whole torrent. A file still short or
// written to a moment ago waits too (see earlyQuiet). A name the import
// refuses anyway stays, so the import still says why.
func onDisk(root string, files []domain.SeenFile) []domain.SeenFile {
	var out []domain.SeenFile
	for _, f := range files {
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		if name == "" || filepath.IsAbs(name) || slices.Contains(strings.Split(filepath.ToSlash(name), "/"), "..") {
			out = append(out, f)
			continue
		}
		if fi, err := os.Stat(inSameNamedFolder(filepath.Join(root, name))); err == nil && fi.Mode().IsRegular() && fi.Size() >= f.Size && time.Since(fi.ModTime()) >= earlyQuiet {
			out = append(out, f)
		}
	}
	return out
}

// earlyReady keeps the files of an unfinished multi-episode torrent that are
// complete and not skipped. A video waits while a bigger one of the same
// episode still comes: the import keeps the biggest of several.
func earlyReady(d domain.Download) []domain.SeenFile {
	var files, coming []domain.SeenFile
	for _, f := range d.FilesSeen {
		switch {
		case f.Priority == 0:
		case f.Progress >= 1:
			files = append(files, f)
		case IsVideo(path.Ext(f.Name)):
			coming = append(coming, f)
		}
	}
	return slices.DeleteFunc(files, func(f domain.SeenFile) bool {
		return IsVideo(path.Ext(f.Name)) && slices.ContainsFunc(coming, func(c domain.SeenFile) bool {
			return c.Size > f.Size && sameEpisode(f.Name, c.Name)
		})
	})
}

// sameEpisode says two file names share an episode.
func sameEpisode(a, b string) bool {
	x := releasename.Parse(path.Base(a), releasename.Hints{Show: true}).Show
	y := releasename.Parse(path.Base(b), releasename.Hints{Show: true}).Show
	if x == nil || y == nil || len(x.Seasons) > 0 && len(y.Seasons) > 0 && !overlap(x.Seasons, y.Seasons) {
		return false
	}
	return overlap(x.Episodes, y.Episodes) || overlap(x.Absolute, y.Absolute) || x.AirDate != "" && x.AirDate == y.AirDate
}

func overlap(a, b []int) bool {
	return slices.ContainsFunc(a, func(n int) bool { return slices.Contains(b, n) })
}

// seenCands lists every file the client reports, finished or not: the size a
// Release is measured by when only some of its files are here.
func seenCands(d domain.Download) []Candidate {
	all := make([]Candidate, 0, len(d.FilesSeen))
	for _, f := range d.FilesSeen {
		// These are reported names, not resolved paths on disk.
		if !filepath.IsLocal(filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))) {
			continue
		}
		all = append(all, Candidate{Path: f.Name, Size: f.Size})
	}
	return all
}

// noneLive is the answer of an import that finds no Slot waiting for the
// download. Placed already, with the rest of the torrent still coming, it
// waits. When imports that ran while the torrent was still coming answered
// every Slot, it ends as one import of the whole torrent would: the
// after-import step with every Slot placed, a refused download with none.
// Else it is an error.
func (im *Importer) noneLive(ctx context.Context, d domain.Download, dr domain.Downloader, early bool) error {
	if early {
		return ErrPackWaiting
	}
	handled, placed, all := im.importedEarly(ctx, d, dr)
	switch {
	case handled && placed:
		if err := mediafiles.SettleNewestImport(ctx, im.Store, d.ID, all); err != nil {
			return err
		}
		im.lateSideFiles(ctx, d, 0)
		if all && im.OnImported != nil {
			im.OnImported(ctx, d.ID)
		}
		return ErrAllImported
	case handled:
		if d.ReleaseID != nil && im.OnDownloadRejected != nil {
			im.OnDownloadRejected(ctx, d.ID)
		}
		return ErrAllImported
	}
	return fmt.Errorf("no Slot of download %d %w", d.ID, errNoneLive)
}

// importedEarly says imports that ran before a multi-file qBittorrent download
// finished left no Slot waiting for its file (handled), whether one of them
// placed a file, and whether each Slot holds a file (all): one may have been
// refused or wait for a person.
func (im *Importer) importedEarly(ctx context.Context, d domain.Download, dr domain.Downloader) (handled, placed, all bool) {
	if dr.Adapter != "qbittorrent" || d.PackFiles != nil || len(d.SlotIDs) < 2 || d.FinishedAt == nil {
		return false, false, false
	}
	all = true
	for _, id := range d.SlotIDs {
		var sl mediafiles.Slot
		if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &sl) != nil {
			return false, false, false
		}
		busy := sl.State == mediafiles.SlotDownloading || sl.State == mediafiles.SlotImporting
		if busy && (sl.ActiveDownloadID == nil || *sl.ActiveDownloadID == d.ID) {
			return false, false, false
		}
		if busy || sl.FileID == nil || sl.ActiveDownloadID != nil && *sl.ActiveDownloadID == d.ID {
			all = false
		}
	}
	found, placed, err := mediafiles.ImportsBefore(ctx, im.Store.Read(), d.ID, *d.FinishedAt)
	return found && err == nil, placed, all
}

// refusedEarly says an import that ran before the torrent finished left one of
// its Slots without a file, so the import of the rest is only part of it.
func refusedEarly(ctx context.Context, q database.Querier, d domain.Download, slots map[int64]*showSlot) bool {
	if d.PackFiles != nil || len(d.SlotIDs) < 2 || d.FinishedAt == nil {
		return false
	}
	for _, ss := range slots {
		if !ss.live && ss.sl.FileID == nil {
			found, _, err := mediafiles.ImportsBefore(ctx, q, d.ID, *d.FinishedAt)
			return found && err == nil
		}
	}
	return false
}

// earlySlots sets aside the Slots of a torrent still downloading that got no
// step yet: their episode file is not complete (or not listed), so they stay
// downloading and no import is held against them. A Slot a file was refused
// for keeps its answer. It reports whether anything is left to place or answer.
func (im *Importer) earlySlots(slots map[int64]*showSlot, ids []int64, root string, plan []mediafiles.PlanStep) bool {
	work := false
	for _, id := range ids {
		ss := slots[id]
		if ss == nil || !ss.live {
			continue
		}
		if ss.step < 0 && ss.lie == "" {
			if _, refused := slotRefusedWhy(root, refLabel(ss.it), plan, ss.sl.ID); !refused {
				ss.live = false
				continue
			}
		}
		work = true
	}
	return work
}

// videosComing is how many videos of an unfinished torrent, or switched off in
// a finished one, are not among the files this import reads, so one finished file is never taken for a download
// that holds a single video.
func videosComing(d domain.Download, cands []Candidate, early bool, names ...string) int {
	if !early && d.PackFiles != nil {
		return 0
	}
	return max(videoFiles(seenCands(d), names...)-videoFiles(cands, names...), 0)
}

// sideReady tells which side files an import may take: every one of a
// finished download (nil), only the complete ones of a torrent still coming.
func sideReady(root string, d domain.Download, early bool) func(string) bool {
	if !early {
		return nil
	}
	ready := map[string]bool{}
	for _, f := range onDisk(root, earlyReady(d)) {
		ready[filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")))] = true
	}
	return func(p string) bool { return ready[filepath.Clean(p)] }
}

// lateSideFiles brings the side files that were not complete yet when their
// episode was imported early, once the whole torrent is here. An episode
// renamed or replaced since is left alone. now is the import running, which
// takes its own.
func (im *Importer) lateSideFiles(ctx context.Context, d domain.Download, now int64) {
	if d.FinishedAt == nil || d.PackFiles != nil || database.SettingOr(ctx, im.Store.Read(), "links", SettingPackEpisodes, "") != "true" || !ReadSideFiles(ctx, im.Store.Read()).On {
		return
	}
	imps, err := database.Select[mediafiles.Import](ctx, im.Store.Read(), "imports", "download_id = ? AND state IN ('done', 'partly_done') ORDER BY id", d.ID)
	if err != nil {
		return
	}
	for _, imp := range imps {
		if imp.ID == now || imp.Kind != "episodes" {
			continue
		}
		res := slices.Clone(imp.Result)
		for i := range res {
			if i < len(imp.Plan) && res[i].Outcome == "placed" && !sameFileSize(imp.Plan[i].SourceFile, imp.Plan[i].TargetPath) {
				res[i].Outcome = "gone"
			}
		}
		im.placeSideFiles(ctx, imp.FromPath, imp.Plan, res, true, nil)
	}
}

// sameFileSize says both files are here and equally long.
func sameFileSize(a, b string) bool {
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && x.Size() == y.Size()
}
