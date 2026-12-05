package shows

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A library named in another language than the details source: no file's
// name is any episode's, which says nothing against its numbers.
func TestAdoptOtherLanguageNamesKeepNumbers(t *testing.T) {
	for _, src := range []string{"tvdb", "tmdb", "tvmaze"} {
		sh := metadata.Show{Source: src, Name: "Show", Year: 2020}
		var vids []library.AdoptVideo
		for i := 1; i <= 10; i++ {
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: i, Absolute: i, Name: fmt.Sprintf("English Title %d", i)})
			vids = append(vids, library.AdoptVideo{Path: fmt.Sprintf("/tv/Show/Season 01/Show - S01E%02d - Deutscher Titel %d [WEBDL-1080p].mkv", i, i), Size: int64(100 - i)})
		}
		for _, f := range mapEpisodeFiles(vids, sh, "aired") {
			if len(f.Episodes) != 1 || f.Check != checkNumber {
				t.Errorf("%s: %s -> %v check=%q why=%q, want one episode by number", src, f.Path, f.Episodes, f.Check, f.Why)
			}
		}
	}
}
