package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// What a plugin that checks finished downloads may answer.
const (
	CheckPass   = "pass"
	CheckReview = "review"
	CheckReject = "reject"
)

// ReviewHeldPrefix starts the reason of a Slot a check held in Review. Import
// again on its card is the person deciding: that import skips the check.
const ReviewHeldPrefix = "held for review by a plugin"

// CheckAsk is one finished download put to the plugins that check imports.
type CheckAsk struct {
	Download domain.Download
	Protocol string
	Kind     string // movie, show or album
	Title    string
	Root     string   // the download's folder on this machine
	Files    []string // full paths of its files
	// Album and Tracks: an album download's album name and the tracks
	// HolyArrs expects, in disc and track order.
	Album  string
	Tracks []CheckTrack
}

// CheckTrack is one track an album download should hold.
type CheckTrack struct {
	Disc, Number int
	Title        string
	Seconds      int
}

// CheckAnswer is the strictest answer of the plugins asked; Reason says why.
type CheckAnswer struct {
	Answer string
	Reason string
}

// askCheck puts the download to the plugins and returns the strictest
// answer. It lets the import go on (pass) when nothing is wired, the
// plugin is down or its answer is unusable: that is the plugin's problem,
// raised elsewhere, never a reason to lose the download.
func (im *Importer) askCheck(ctx context.Context, sl mediafiles.Slot, d domain.Download, dr domain.Downloader, kind, title, root string, by domain.Actor) CheckAnswer {
	if im.Check == nil || (sl.LastReason != nil && strings.HasPrefix(*sl.LastReason, ReviewHeldPrefix)) {
		// A person pressed Import again on a held download: they have decided.
		return CheckAnswer{Answer: CheckPass}
	}
	var files []string
	for _, f := range d.FilesSeen {
		files = append(files, inSameNamedFolder(filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")))))
	}
	ask := CheckAsk{Download: d, Protocol: dr.Protocol, Kind: kind, Title: title, Root: root, Files: files}
	if kind == "album" {
		ask.Album, ask.Tracks = albumTracks(ctx, im.Store.Read(), sl.ItemID)
	}
	return im.Check(ctx, ask)
}

// checkBeforeImport runs the plugin check for a download about to be
// imported. handled is true when it ended the import: the files stay
// where they are and the Slot goes to Review (review) or the Release is
// turned down and searched again (reject).
func (im *Importer) checkBeforeImport(ctx context.Context, d domain.Download, dr domain.Downloader, sl mediafiles.Slot, kind string, by domain.Actor) (imp *mediafiles.Import, handled bool, err error) {
	// Ask when any Slot of the download still waits for it, not only the
	// first one: the others of a pack or album may be live while it is not.
	live := false
	for _, id := range d.SlotIDs {
		var s mediafiles.Slot
		if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &s) == nil && (s.State == mediafiles.SlotDownloading || s.State == mediafiles.SlotImporting) &&
			(s.ActiveDownloadID == nil || *s.ActiveDownloadID == d.ID) {
			live = true
			break
		}
	}
	if !live {
		return nil, false, nil // the import's own checks answer these
	}
	root, ok := domain.MapPath(d.SavePath, dr.PathMap)
	if !ok {
		return nil, false, nil
	}
	ans := im.askCheck(ctx, sl, d, dr, kind, titleOf(ctx, im.Store.Read(), sl.ItemID), root, by)
	if ans.Answer == CheckReview || ans.Answer == CheckReject {
		// Hold or refuse under the files lock, so no other import of this
		// download places files between the Slot reads below and the writes.
		defer im.Store.LockFiles()()
	}
	switch ans.Answer {
	case CheckReview:
		why := ReviewHeldPrefix
		if ans.Reason != "" {
			why += ": " + ans.Reason
		}
		imp = &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: kind, Plan: []mediafiles.PlanStep{}, Result: []mediafiles.PlaceResult{}, Mode: "auto", State: "held"}
		err = im.Store.Write(ctx, func(tx *sql.Tx) error {
			for _, id := range d.SlotIDs {
				var s mediafiles.Slot
				if mediafiles.LoadSlot(ctx, tx, id, &s) != nil || (s.State != mediafiles.SlotDownloading && s.State != mediafiles.SlotImporting) ||
					(s.ActiveDownloadID != nil && *s.ActiveDownloadID != d.ID) {
					continue
				}
				if s.State == mediafiles.SlotDownloading {
					if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotImporting, "importing", by); err != nil {
						return err
					}
				}
				if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotNeedsADecision, why, by); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return nil, true, err
		}
		for _, id := range d.SlotIDs {
			im.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotNeedsADecision, "reason": why})
		}
		return imp, true, nil
	case CheckReject:
		lie := "a plugin turned the download down"
		if ans.Reason != "" {
			lie += ": " + ans.Reason
		}
		for _, id := range d.SlotIDs {
			var s mediafiles.Slot
			if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &s) != nil || (s.State != mediafiles.SlotDownloading && s.State != mediafiles.SlotImporting) ||
				(s.ActiveDownloadID != nil && *s.ActiveDownloadID != d.ID) {
				continue
			}
			i := &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: kind, Plan: []mediafiles.PlanStep{}, Result: []mediafiles.PlaceResult{}, Mode: "auto", State: "planned"}
			to, err := im.reject(ctx, i, s, d, lie, by, s.FileID != nil, mediafiles.SlotKept(s, false, false))
			if err != nil {
				return i, true, err
			}
			imp = i
			slotID, dlID := s.ID, d.ID
			e := &domain.Event{Actor: by, Kind: "import_rejected", SlotID: &slotID, DownloadID: &dlID, Summary: "Import rejected: " + lie,
				Data: map[string]any{"import_id": i.ID, "release_id": d.ReleaseID, "reason": lie}, GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
			if im.Store.AddEvent(ctx, e) == nil {
				im.publish("event", e)
			}
			im.publish("slot", map[string]any{"id": s.ID, "state": to, "reason": lie})
			im.publish("import", i)
			if im.OnRejected != nil {
				im.OnRejected(ctx, s.ID)
			}
		}
		if imp == nil {
			return nil, false, nil
		}
		if im.OnDownloadRejected != nil {
			im.OnDownloadRejected(ctx, d.ID)
		}
		return imp, true, nil
	}
	return nil, false, nil
}
