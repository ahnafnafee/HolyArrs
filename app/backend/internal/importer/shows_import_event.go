package importer

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// noteCleanupWait: a partly done torrent on a Downloader that removes after
// seeding stays until the rest is in; History names what it waits for.
func (im *Importer) noteCleanupWait(ctx context.Context, d domain.Download, slots map[int64]*showSlot, e *domain.Event) {
	var dr domain.Downloader
	if database.Get(ctx, im.Store.Read(), "downloaders", d.DownloaderID, &dr) != nil || dr.Protocol != "torrent" || dr.AfterImport != "remove" {
		return
	}
	wait, err := mediafiles.CleanupWaiting(ctx, im.Store.Read(), map[int64][]int64{d.ID: d.SlotIDs})
	if err != nil {
		return
	}
	labels := []string{}
	for _, id := range wait[d.ID] {
		if ss, ok := slots[id]; ok {
			labels = append(labels, refLabel(ss.it))
		}
	}
	// A video no episode fits holds the torrent too (#2571).
	if left, err := mediafiles.UnmatchedWaiting(ctx, im.Store.Read(), []int64{d.ID}); err == nil {
		labels = append(labels, left[d.ID]...)
	}
	if len(labels) == 0 {
		return
	}
	e.Data["cleanup_wait"] = labels
}

// showImportSummary is the History line of a show import, and the Slots it
// placed.
func showImportSummary(state string, placed int, unpackWhy string, slotIDs []int64, slots map[int64]*showSlot) (string, []int64) {
	var placedLabels []string
	placedIDs := []int64{}
	for _, id := range slotIDs {
		if slots[id].outcome == "placed" {
			placedLabels = append(placedLabels, refLabel(slots[id].it))
			placedIDs = append(placedIDs, id)
		}
	}
	summary := fmt.Sprintf("Import %s: %d placed", state, placed)
	if len(placedLabels) > 0 {
		summary += " (" + strings.Join(placedLabels, ", ") + ")"
	}
	if placed == 0 && state == "failed" {
		why := unpackWhy
		for _, id := range slotIDs {
			if why == "" && slots[id].reason != "" {
				why = slots[id].reason
			}
		}
		if why != "" {
			summary = "Import failed: " + why
		}
	}
	return summary, placedIDs
}

// publishSlotOutcomes sends each live slot's new state and records an
// event for every slot the download did not hold or lied about.
func (im *Importer) publishSlotOutcomes(ctx context.Context, d domain.Download, ids []int64, slots map[int64]*showSlot, importID, titleID int64, by domain.Actor) {
	ti, dl := titleID, d.ID
	for _, id := range ids {
		ss := slots[id]
		if ss.live && ss.to != "" {
			im.publish("slot", map[string]any{"id": id, "state": ss.to, "reason": ss.reason})
		}
		if ss.outcome == "lied" || ss.outcome == "missing" {
			slotID := id
			e := &domain.Event{Actor: by, Kind: "import_rejected", TitleID: &ti, SlotID: &slotID, DownloadID: &dl,
				Summary: "Import rejected for " + refLabel(ss.it) + ": " + ss.reason,
				Data:    map[string]any{"import_id": importID, "release_id": d.ReleaseID, "reason": ss.reason}, GroupKey: "slot:" + strconv.FormatInt(id, 10)}
			if im.Store.AddEvent(ctx, e) == nil {
				im.publish("event", e)
			}
		}
	}
}

// anyMissing says whether a live slot found nothing for it in the download.
func anyMissing(ids []int64, slots map[int64]*showSlot) bool {
	for _, id := range ids {
		if ss := slots[id]; ss != nil && ss.live && ss.outcome == "missing" {
			return true
		}
	}
	return false
}

// unmatchedFiles names the videos of a plan no episode fits.
func unmatchedFiles(plan []mediafiles.PlanStep) []string {
	var out []string
	for _, st := range plan {
		if st.Unmatched {
			out = append(out, filepath.Base(st.SourceFile))
		}
	}
	return out
}
