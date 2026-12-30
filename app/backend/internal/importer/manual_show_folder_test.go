package importer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A file with no show in its name takes it from the nearest folder that has
// one, past season folders, and never from an import place.
func TestByShowFolder(t *testing.T) {
	refs := []mediafiles.TitleRef{
		{ID: 1, Name: "Copper Valley", Year: 2005, Kind: "show"},
		{ID: 2, Name: "Downloads", Year: 2010, Kind: "show"},
		{ID: 3, Name: "Copper Valley", Year: 2005, Kind: "movie"},
	}
	for path, want := range map[string]int64{
		"/downloads/Copper.Valley.2005-2017.hdrip_[grp]/Season_01/s01e04_Cute.Flood.avi": 1,
		"/downloads/Copper Valley (2005-2017)/Season 2/s02e01.mkv":                       1,
		"/downloads/Copper Valley (2005)/S03/s03e02 - Flood.mkv":                         1,
		"/downloads/Copper Valley/Season 1/s01e01.mkv":                                   1,
		"/downloads/Copper Valley/s01e01.mkv":                                            1,
		"/downloads/Copper Valley/Extras/Season 1/s01e01.mkv":                            0, // the nearest name decides
		"/downloads/Copper Valley/Silver Ridge/Season 1/s01e01.mkv":                      0,
		"/downloads/Copper Valley (1978)/Season 1/s01e01.mkv":                            0, // another show of that name
		"/downloads/Copper Valley/Season 1/Silver.Ridge.S01E01.mkv":                      0, // the file names its show
		"/downloads/Copper Valley/Season 1/notes.mkv":                                    0,
		"/downloads/Season 1/s01e01.mkv":                                                 0, // an import place is no show
	} {
		var got int64
		f := &ByHandFile{Path: filepath.FromSlash(path), Size: 700 << 20}
		p := releasename.Parse(filepath.Base(f.Path), releasename.Hints{Size: f.Size})
		if m, _ := matchByHand(f, p, refs, []string{filepath.FromSlash("/downloads")}); m.Title != nil {
			got = m.Title.ID
		}
		if got != want {
			t.Errorf("%s: title %d, want %d", path, got, want)
		}
	}
}

// Import by hand guesses every episode of a pack whose show is named only by
// the folder above its season folders, also when one season is scanned.
func TestScanByHandShowNamedAboveSeasonFolders(t *testing.T) {
	w := showSetup(t, nil)
	place := t.TempDir()
	season := filepath.Join(place, "Copper.Valley.2025-2027.hdrip_[grp]", "Season_01")
	write(t, filepath.Join(season, "s01e01_Pilot.avi"), 2048)
	write(t, filepath.Join(season, "s01e02_Flood.avi"), 2048)
	im := &Importer{Store: w.s, SavePath: place}
	for _, root := range []string{place, season} {
		sc, err := im.ScanByHand(context.Background(), root)
		if err != nil || len(sc.Files) != 2 {
			t.Fatalf("scan %s: %+v %v", root, sc, err)
		}
		for i, f := range sc.Files {
			if f.Guess.SlotID != w.slots[i+1] || f.Guess.Confidence < MinConfidence {
				t.Errorf("%s: guessed %+v, want slot %d", f.Name, f.Guess, w.slots[i+1])
			}
		}
	}
}
