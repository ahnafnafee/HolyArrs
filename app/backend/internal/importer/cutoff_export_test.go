package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CutOff is a title whose upgrade was cut off, for tests outside this package.
type CutOff struct {
	Store                                *database.Store
	Lib, OldRel                          string
	OldID, VersionID, SlotID, DownloadID int64
}

// CutOffUpgrade runs a real movie upgrade and stops it at stage. The better
// copy gets the old one's name when sameName is set.
func CutOffUpgrade(t *testing.T, sameName bool, stage string) CutOff {
	t.Helper()
	old := oldSameName
	if !sameName {
		old = "Dune - Part Two (2024) 720p WEB"
	}
	w, _, id := upgradeWorld(t, properName, properName, old)
	heldSQL(t, w, "UPDATE slots SET active_download_id = ?", w.dlID)
	cutShort(t, w, stage)
	return CutOff{Store: w.s, Lib: w.lib, OldRel: movieFile(t, w, id).RelativePath, OldID: id, VersionID: w.vID, SlotID: w.slotID, DownloadID: w.dlID}
}

// CutOffEpisode is CutOffUpgrade for one episode, whose better copy gets the
// old one's name.
func CutOffEpisode(t *testing.T, stage string) CutOff {
	t.Helper()
	w := showSetup(t, []int{1}, ep(1))
	id, rel := oldAt(t, w.s, w.lib, targets(t, w.s, w.dlID)[0].TargetPath, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, stage)
	return CutOff{Store: w.s, Lib: w.lib, OldRel: rel, OldID: id, VersionID: w.vID, SlotID: w.slots[1], DownloadID: w.dlID}
}

// CutOffTrack is CutOffEpisode for one track of an album.
func CutOffTrack(t *testing.T, stage string) CutOff {
	t.Helper()
	w := albumSetup(t, 1, "01 - Dawn.flac")
	var vID int64
	if err := w.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", w.slots[0]).Scan(&vID); err != nil {
		t.Fatal(err)
	}
	id, rel := oldAt(t, w.s, w.lib, targets(t, w.s, w.dlID)[0].TargetPath, vID, w.slots[0], 100)
	cutImport(t, w.s, w.dlID, stage)
	return CutOff{Store: w.s, Lib: w.lib, OldRel: rel, OldID: id, VersionID: vID, SlotID: w.slots[0], DownloadID: w.dlID}
}
