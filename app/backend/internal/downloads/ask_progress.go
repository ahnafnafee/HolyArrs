package downloads

import (
	"context"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// progressPhases are the phases still on the way to the library, in the
// order a group of downloads is named by: one still moving first, then one
// being imported, then one that waits on a person.
var progressPhases = []string{"downloading", "stalled", "paused", "waiting", "importing", "waiting_to_import", "needs_a_decision", "import_refused"}

// Progress adds up the downloads that these Slots wait on, with each one's
// phase as the Downloads screen says it. Nil when nothing is on the way.
func (a *Web) Progress(ctx context.Context, downloadIDs []int64) (*domain.DownloadProgress, error) {
	if len(downloadIDs) == 0 {
		return nil, nil
	}
	db := a.read()
	var ds []domain.Download
	var slotIDs, relIDs, doneIDs []int64
	var readErr error
	inChunks(downloadIDs, func(part []any, marks string) {
		got, err := database.Select[domain.Download](ctx, db, "downloads", "id IN ("+marks+")", part...)
		if err != nil {
			readErr = err
		}
		ds = append(ds, got...)
	})
	if readErr != nil {
		return nil, readErr
	}
	for _, d := range ds {
		slotIDs = append(slotIDs, d.SlotIDs...)
		if d.ReleaseID != nil {
			relIDs = append(relIDs, *d.ReleaseID)
		}
		if d.State == "finished" {
			doneIDs = append(doneIDs, d.ID)
		}
	}
	// Someone is watching: the reader reads faster, as for the Downloads screen.
	if a.syncOn() {
		a.DLSync.Watched()
	}
	names := a.downloaderNames(ctx)
	slots := slotInfos(ctx, db, slotIDs)
	rels := releaseNames(ctx, db, relIDs)
	var refused map[int64]string
	if len(doneIDs) > 0 {
		refused, _ = mediafiles.RefusedDownloads(ctx, db, doneIDs)
	}
	out := &domain.DownloadProgress{}
	best := len(progressPhases)
	var sum, weighted float64
	var done, eta int64
	sized, timed, moving := true, true, false
	for _, d := range ds {
		si := slotInfo{}
		if len(d.SlotIDs) > 0 {
			si = slots[d.SlotIDs[0]]
		}
		ph := phase(d, ownSlotState(d, slots))
		if si.kind == "show" || si.kind == "artist" {
			ph = phaseOfMany(d, linesOf(d.ID, d.SlotIDs, slots))
		}
		if _, ok := refused[d.ID]; ok {
			ph = "import_refused"
		}
		if ph == "needs_a_decision" && waitingForFiles(d, slots) {
			ph = "waiting_to_import"
		}
		rank := slices.Index(progressPhases, ph)
		if rank < 0 {
			continue
		}
		best = min(best, rank)
		out.Downloads++
		view := DownloadViewOf(d)
		got := 1.0 // the Downloader is done with it
		if view.Active {
			got = min(max(d.Progress, 0), 1)
			moving = true
			if d.ETA == nil || *d.ETA < 0 {
				timed = false
			} else {
				eta = max(eta, *d.ETA)
			}
		}
		var size int64
		if d.ReleaseID != nil {
			size = rels[*d.ReleaseID].size
		}
		// A torrent's real size, as the Downloads screen shows it.
		if a.DLSync != nil && names[d.DownloaderID].Protocol == "torrent" {
			if s := a.storeSize(d.DownloaderID, strings.ToLower(d.ExternalID)); s > 0 {
				size = s
			}
		}
		sum += got
		if size <= 0 {
			sized = false
			continue
		}
		out.Size += size
		weighted += got * float64(size)
		done += int64(got * float64(size))
	}
	if out.Downloads == 0 {
		return nil, nil
	}
	out.Phase = progressPhases[best]
	if sized {
		left := out.Size - done
		out.SizeDone, out.SizeLeft = &done, &left
		out.Progress = weighted / float64(out.Size)
	} else {
		// A size is missing: every download counts the same.
		out.Size, out.Progress = 0, sum/float64(out.Downloads)
	}
	if moving && timed {
		out.ETA = &eta
	}
	return out, nil
}
