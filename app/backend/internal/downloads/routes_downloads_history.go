package downloads

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ViewMax is the most downloads of HolyArrs' own one view answer carries
// besides those openSQL picks; the page asks for more as it scrolls.
const ViewMax = 5000

// viewLimit reads ?limit= for the view: 100 by default, and a bigger number
// is cut to ViewMax rather than ignored.
func viewLimit(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return 100
	}
	return min(n, ViewMax)
}

// ownState is where a download of HolyArrs' own stands for the tabs, from
// HolyArrs' records alone: its phase, the state of its first Slot, whether
// another copy replaced it, and whether it waits for files to arrive.
type ownState struct {
	phase, slot       string
	replaced, pending bool
}

// ownStateOf works out a download's ownState. The view's rows and the count
// of the history it leaves out both use it, so the two always agree.
func ownStateOf(d domain.Download, slots map[int64]slotInfo, refused map[int64]string) ownState {
	var o ownState
	var kind string
	if len(d.SlotIDs) > 0 {
		if si, ok := slots[d.SlotIDs[0]]; ok && si.full {
			o.slot, kind = si.line.State, si.kind
		}
	}
	// An upgrade reuses the Slot: an earlier download does not take its state (#1933).
	o.phase = phase(d, ownSlotState(d, slots))
	if kind == "show" || kind == "artist" {
		o.phase = phaseOfMany(d, linesOf(d.ID, d.SlotIDs, slots))
	}
	// A finished download whose own import was refused says so, whatever its
	// Slot did next.
	if _, ok := refused[d.ID]; ok {
		o.phase = "import_refused"
	}
	if o.phase == "needs_a_decision" && waitingForFiles(d, slots) {
		o.phase, o.pending = "waiting_to_import", true
	}
	o.replaced = (d.State == "failed" || d.State == "vanished") && o.slot != "" &&
		o.slot != string(mediafiles.SlotFailed) && o.slot != string(mediafiles.SlotNeedsADecision)
	return o
}

// ownRest counts, per Downloader id and stage, the downloads of HolyArrs'
// own a view answer left out, in the shape of outsideRest so the page adds
// them to its tabs the same way.
func ownRest(ctx context.Context, db *sql.DB, older []domain.Download, names map[int64]domain.Downloader, inClient map[clientKey]bool) map[string]RestOf {
	rest := map[string]RestOf{}
	keep := older[:0:0]
	for _, d := range older {
		if d.ExternalID == "" || !inClient[clientKey{d.DownloaderID, strings.ToLower(d.ExternalID)}] {
			keep = append(keep, d)
		}
	}
	older = keep
	if len(older) == 0 {
		return rest
	}
	slotIDs, doneIDs := []int64{}, []int64{}
	for _, d := range older {
		slotIDs = append(slotIDs, d.SlotIDs...)
		if d.State == "finished" {
			doneIDs = append(doneIDs, d.ID)
		}
	}
	// Many downloads share a Slot (every try of one episode), so each is read once.
	slices.Sort(slotIDs)
	slots := slotInfos(ctx, db, slices.Compact(slotIDs))
	refused := map[int64]string{}
	if len(doneIDs) > 0 {
		refused, _ = mediafiles.RefusedDownloads(ctx, db, doneIDs)
	}
	for _, d := range older {
		o := ownStateOf(d, slots, refused)
		row := DownloadRow{DownloadView: DownloadViewOf(d), Phase: o.phase, Replaced: o.replaced}
		k := strconv.FormatInt(d.DownloaderID, 10)
		e, ok := rest[k]
		if !ok {
			e = RestOf{Protocol: names[d.DownloaderID].Protocol, Stages: map[string]int{}}
		}
		e.Stages[stageOf(row)]++
		rest[k] = e
	}
	return rest
}
