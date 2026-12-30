package importer

import (
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The show folder as people write it: a plain year, Specials and disc folders
// in between, a movie of the same name in the library, and import places
// written with a slash at the end.
func TestMatchByHandShowFolderLayouts(t *testing.T) {
	refs := []mediafiles.TitleRef{
		{ID: 1, Name: "Copper Valley", Year: 2005, Kind: "show"},
		{ID: 2, Name: "Copper Valley", Year: 2005, Kind: "movie"},
		{ID: 3, Name: "Downloads", Year: 2010, Kind: "show"},
		{ID: 4, Name: "Harbor 1999", Year: 1975, Kind: "show"},
		{ID: 5, Name: "1923", Year: 2022, Kind: "show"},
		{ID: 6, Name: "Twin Pines", Year: 1990, Kind: "show"},
		{ID: 7, Name: "Twin Pines", Year: 2017, Kind: "show"},
		{ID: 8, Name: "TV", Year: 2014, Kind: "show"},
		{ID: 9, Name: "Night Ferry", Year: 2012, Kind: "movie"},
	}
	roots := showFolderStops(ByHandPlaces{Downloaders: []string{"/downloads/"}, Downloads: []string{"/other/tv/Season 1"}})
	for path, want := range map[string]int64{
		"/downloads/Copper.Valley.2005/Season 01/s01e01.mkv":         1,
		"/downloads/Copper.Valley.2005-2017/Season_01/s01e01.mkv":    1,
		"/downloads/Copper Valley 2005/s01e01.mkv":                   1,
		"/downloads/Copper Valley/Specials/s00e01.mkv":               1,
		"/downloads/Copper Valley/Season 1/Disc 1/s01e01.mkv":        1,
		"/downloads/Copper Valley/Season 1/CD2/s01e09.mkv":           1,
		"/downloads/Copper Valley/s01e01.mkv":                        1, // not the movie of that name
		"/downloads/Copper Valley (2005)/s01e01.mkv":                 1,
		"/downloads/Copper Valley/1x01.mkv":                          1,
		"/downloads/Harbor 1999/Season 1/s01e01.mkv":                 4, // the year is part of the name
		"/downloads/1923/Season 1/s01e01.mkv":                        5,
		"/downloads/Twin.Pines.2017/Season 1/s01e01.mkv":             7,
		"/downloads/Twin.Pines.1990-1991/Season 1/s01e01.mkv":        6,
		"/downloads/Twin Pines/Season 1/s01e01.mkv":                  0, // two shows of that name
		"/downloads/Copper.Valley.1978/Season 1/s01e01.mkv":          0, // another show of that name
		"/downloads/Copper.Valley.1978-1980/Season_01/s01e01.mkv":    0,
		"/downloads/Specials/s00e01.mkv":                             0,
		"/downloads/Season 1/s01e01.mkv":                             0, // an import place is no show
		"/other/tv/Season 1/s01e01.mkv":                              0, // nor is what holds a finished download
		"/downloads/Copper Valley/Season 1/Silver.Ridge.S01E01.mkv":  0,
		"/downloads/Copper Valley (2005)/Copper.Valley.2005.mkv":     2, // a movie file stays a movie
		"/downloads/Copper Valley (2005)/movie.mkv":                  2,
		"/downloads/[Grp] Copper Valley [1080p]/Season 1/s01e01.mkv": 1,
		"/downloads/Copper Valley/Season 2/s02e02 - Part 2.mkv":      1,
		"/downloads/Copper Valley/Season 2/Part 2.mkv":               0, // "Part 2" names no season
		"/downloads/Copper Valley/Season 2/[Grp] (Part 2).mkv":       0,
		"/downloads/Copper Valley/Specials/pt1.mkv":                  0,
		"/downloads/Night Ferry (2012)/Part 1.mkv":                   9, // a movie in parts
		"/downloads/Copper Valley (2005)/Part One.mkv":               2,
		"/downloads/Night Ferry (2012)/s01e01.mkv":                   0, // an episode is no movie
	} {
		f := &ByHandFile{Path: filepath.FromSlash(path), Size: 700 << 20}
		p := releasename.Parse(filepath.Base(f.Path), releasename.Hints{Size: f.Size})
		if p.Title.Value == "" {
			p = releasename.Parse(filepath.Base(filepath.Dir(f.Path)), releasename.Hints{Size: f.Size})
		}
		var got int64
		if m, _ := matchByHand(f, p, refs, roots); m.Title != nil {
			got = m.Title.ID
		}
		if got != want {
			t.Errorf("%s: title %d, want %d", path, got, want)
		}
	}
}
