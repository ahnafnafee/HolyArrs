package importer

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A stuck hold is an old copy that was moved to the holding folder for a
// replacement that was then not placed, and could not be put back. Its row
// follows it into the holding folder, so Recently deleted lists it with
// Restore, and hold_unresolved keeps the clean-up from deleting it: it is
// often the only copy. Restore clears the mark.

// recordStuckHoldTx points the old copy's row at where it really is and frees
// the Slots that still named it, inside the import's own write.
func recordStuckHoldTx(tx *sql.Tx, libPath, held string, fileID int64, by domain.Actor) (string, error) {
	rel, err := filepath.Rel(libPath, held)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	return rel, mediafiles.MarkStuckHoldTx(tx, fileID, rel, database.FormatTime(time.Now().UTC()), actorText(by))
}

// stuckHoldEvents tells the person: a warning that the old copy could not be
// put back, and the usual held note that Restore reads its old place from.
func (im *Importer) stuckHoldEvents(ctx context.Context, titleID, slotID, fileID int64, from, to string, why error, by domain.Actor) {
	group := "slot:" + strconv.FormatInt(slotID, 10)
	for _, e := range []*domain.Event{
		{Actor: by, Kind: "file_hold_failed", TitleID: &titleID, SlotID: &slotID, GroupKey: group,
			Summary: "Could not put the old copy back: " + why.Error() + "; it waits in Recently deleted",
			Data:    map[string]any{"file_id": fileID, "path": from, "held": to, "put_back": false}},
		{Actor: by, Kind: domain.EventFileHeld, TitleID: &titleID, GroupKey: group,
			Summary: "Moved " + filepath.Base(from) + " to the holding folder",
			Data:    map[string]any{"file_id": fileID, "from": from, "to": to}},
	} {
		if im.Store.AddEvent(ctx, e) == nil {
			im.publish("event", e)
		}
	}
}

type stuckHold struct {
	fileID   int64
	from, to string
	why      error
}

// recordStuckHolds records old copies that could not be put back outside an
// import's own write (writeWithStuck is for inside it).
func (im *Importer) recordStuckHolds(ctx context.Context, libPath string, titleID, slotID int64, stuck []stuckHold, by domain.Actor) {
	for _, h := range stuck {
		rel := ""
		if err := im.Store.Write(ctx, func(tx *sql.Tx) error {
			var err error
			rel, err = recordStuckHoldTx(tx, libPath, h.to, h.fileID, by)
			return err
		}); err != nil {
			log.Printf("importer: recording the old copy left in %s: %v", h.to, err)
			continue
		}
		im.stuckHoldEvents(ctx, titleID, slotID, h.fileID, h.from, rel, h.why, by)
	}
}

// RecordStuckHold records one old copy that a cut-off import left at held and
// that a removal could not put back. It fails when that is not written down, so
// the title is not removed before.
func (im *Importer) RecordStuckHold(ctx context.Context, libPath string, titleID int64, f mediafiles.File, held string, why error, by domain.Actor) error {
	rel := ""
	if err := im.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		if rel, err = recordStuckHoldTx(tx, libPath, held, f.ID, by); err != nil {
			return err
		}
		if fi, serr := os.Stat(held); serr == nil { // a rescan may have read the size from the new copy
			err = mediafiles.SetFileSizeTx(tx, f.ID, fi.Size())
		}
		return err
	}); err != nil {
		return err
	}
	var slotID int64
	if len(f.SlotIDs) > 0 {
		slotID = f.SlotIDs[0]
	}
	im.stuckHoldEvents(ctx, titleID, slotID, f.ID, f.RelativePath, rel, why, by)
	return nil
}
