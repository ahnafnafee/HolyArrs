package sources

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// searchingGone is the reason a Slot carries while a hand search for a copy
// gone from disk runs; SweepSearching reads it after a restart.
const searchingGone = "searching by hand: its file is gone from disk"

// copyGone reports whether the Slot's File is marked missing from disk, and
// whether that copy is protected.
func (s *Searcher) copyGone(ctx context.Context, sl mediafiles.Slot) (gone, protected bool) {
	if sl.FileID == nil {
		return false, false
	}
	var f mediafiles.File
	if err := mediafiles.LoadFile(ctx, s.Store.Read(), *sl.FileID, &f); err != nil {
		return false, false
	}
	return f.State == "missing", f.Protected
}

// goneToFill reports whether a person's search for a season or an album may
// fill the Slot anew: its File is gone from disk and is not protected.
func (s *Searcher) goneToFill(ctx context.Context, sl mediafiles.Slot) bool {
	if sl.State != mediafiles.SlotInLibrary {
		return false
	}
	gone, protected := s.copyGone(ctx, sl)
	return gone && !protected
}

// searchingWhy is the reason for moving a Slot to searching: searchingGone
// for one In library, so a search cut off puts it back there.
func searchingWhy(sl mediafiles.Slot, why string) string {
	if sl.State == mediafiles.SlotInLibrary {
		return searchingGone
	}
	return why
}
