package sources

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Slot that got a release or its file another way while its search ran is
// left alone when that search ends with nothing, or with no answer at all.
func TestEndSearch_LeavesASlotThatMovedOn(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		for _, now := range []mediafiles.SlotState{mediafiles.SlotChosen, mediafiles.SlotDownloading, mediafiles.SlotImporting, mediafiles.SlotInLibrary, mediafiles.SlotBetterWanted, mediafiles.SlotSearching} {
			t.Run(fmt.Sprint(status, now), func(t *testing.T) {
				var f fixture
				srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
					exec(t, f, "UPDATE slots SET state = ? WHERE id = ?", string(now), f.slotID)
					w.WriteHeader(status)
					_, _ = w.Write([]byte(feedOf()))
				})
				f = seed(t, srv.URL+"/api")
				runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"by_hand": true})
				want := now
				if now == mediafiles.SlotSearching {
					want = mediafiles.SlotWanted // nothing else took it: it rests as always
				}
				if st := slotState(t, f).State; st != want {
					t.Fatalf("slot %s, want %s", st, want)
				}
			})
		}
	}
}
