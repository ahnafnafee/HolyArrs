package shows

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A folder scan reads a season name a person gave the way a search does, also
// when release names number the show's seasons another way.
func TestFolderScanReadsSeasonWords(t *testing.T) {
	for _, src := range []string{"tmdb", "tvdb"} {
		for _, alt := range []bool{false, true} {
			sh := metadata.Show{Source: src, Name: "Some Heroes", Seasons: []metadata.Season{{Number: 1, Name: "Season 1"}, {Number: 2, Name: "Season 2"},
				{Number: 3, Name: "Universe Creation Arc"}, {Number: 3, Name: "Big Bang Mission", First: 1}, {Number: 4, Name: "Season 4"}, {Number: 4, Name: "Big Bang Mission", First: 12}}}
			for s, n := range []int{6, 13, 11, 8} {
				for e := 1; e <= n; e++ {
					ep := metadata.Episode{Season: s + 1, Number: e, Absolute: len(sh.Episodes) + 1}
					switch {
					case alt && s == 1 && e > 7:
						ep.AltSeason, ep.AltEpisode = 3, e-7
					case alt && s >= 2:
						ep.AltSeason, ep.AltEpisode = s+2, e
					}
					sh.Episodes = append(sh.Episodes, ep)
				}
			}
			for file, want := range map[string]string{"- 05": "[[3 5]]", "- 12": "[[4 1]]", "S01E05": "[[3 5]]", "S03E05": "[[3 5]]", "S04E01": "[[4 1]]",
				"- 20": "[]", "- 11-12": "[]", "[05]": "[]", "1x05": "[]", "OVA - 01": "[]", "Part II": "[]", "S5 - 05": "[]"} {
				if alt && file == "S5 - 05" {
					want = "[[4 5]]" // releases call season 4 so here
				}
				vids := []library.AdoptVideo{{Path: "Some Heroes/[Desu] Some Heroes Big Bang Mission " + file + " [1080p].mkv", Size: 1}}
				if got := fmt.Sprint(mapEpisodeFiles(vids, sh, "aired")[0].Keys); got != want {
					t.Errorf("%s, numbered another way %v, %s: %s, want %s", src, alt, file, got, want)
				}
			}
		}
	}
}
