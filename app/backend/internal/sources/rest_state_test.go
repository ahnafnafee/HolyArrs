package sources

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestRestSlotStateKeepsPresentFileBetterWanted(t *testing.T) {
	for _, tc := range []struct {
		from    mediafiles.SlotState
		hasFile bool
		want    mediafiles.SlotState
	}{
		{mediafiles.SlotWanted, true, mediafiles.SlotBetterWanted},
		{mediafiles.SlotWanted, false, mediafiles.SlotWanted},
		{mediafiles.SlotBetterWanted, false, mediafiles.SlotBetterWanted},
		{mediafiles.SlotNotOutYet, true, mediafiles.SlotNotOutYet},
	} {
		if got := restSlotState(tc.from, tc.hasFile); got != tc.want {
			t.Errorf("restSlotState(%q, %v) = %q, want %q", tc.from, tc.hasFile, got, tc.want)
		}
	}
}
