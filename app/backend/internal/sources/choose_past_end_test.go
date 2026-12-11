package sources

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// "Pick anyway" on a loosely named finale split in two (E03E04) while the
// show keeps it as one episode (E03) sends it to E03 (#1616).
func TestChoose_LooseNameFinaleOnePastTheSeason(t *testing.T) {
	f, sr, rel := seasonSearchRel(t, "Watch.Copper.Valley.S01E03E04.720p.HDTV.x264-QUILL", nil)
	if len(rel.MatchedSlotIDs) != 0 {
		t.Fatalf("matched %v; the case needs a name that matches none", rel.MatchedSlotIDs)
	}
	ch, err := sr.Choose(context.Background(), rel.ID, 0, true, domain.System)
	if err != nil || !ch.Forced {
		t.Fatalf("forced: %+v %v", ch, err)
	}
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		if chosen := f.state(t, l) == mediafiles.SlotChosen; chosen != (l == "S01E03") {
			t.Errorf("%s chosen = %v", l, chosen)
		}
	}
}
