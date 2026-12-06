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

// Season 5 of The Expanse named in French: "Tribus" is one edit from its
// own episode's name, "Tribes". A name close to the episode its numbers give
// says nothing against them, so it no longer leaves the whole season to be
// placed by hand.
func TestAdoptOtherLanguageNameCloseToItsOwnEpisode(t *testing.T) {
	english := []string{"Exodus", "Churn", "Mother", "Gaugamela", "Down and Out", "Tribes", "Oyedeng", "Hard Vacuum", "Winnipesaukee", "Nemesis Games"}
	french := []string{"L'Exode", "Bouleversements", "Mère", "Gaugamela", "Défaits", "Tribus", "Oyedeng", "Le Vide", "Winnipesaukee", "Les Jeux de Némésis"}
	for _, src := range []string{"tvdb", "tmdb", "tvmaze"} {
		sh := metadata.Show{Source: src, Name: "The Expanse", Year: 2015}
		var vids []library.AdoptVideo
		for i, name := range english {
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 5, Number: i + 1, Absolute: 47 + i, Name: name})
			vids = append(vids, library.AdoptVideo{Path: fmt.Sprintf("The Expanse (2015)/s05/The Expanse - S05E%02d - %s 2160p HDR x265-Amen.mkv", i+1, french[i]), Size: int64(100 - i)})
		}
		for _, f := range mapEpisodeFiles(vids, sh, "aired") {
			if len(f.Episodes) != 1 || f.Check != checkNumber && f.Check != checkAgree {
				t.Errorf("%s: %s -> %v check=%q why=%q, want one episode", src, f.Path, f.Episodes, f.Check, f.Why)
			}
		}
	}
}

// A name close to another episode's name than its numbers' still speaks
// against them, when it is long enough to be a close name.
func TestAdoptNameCloseToAnotherEpisodeStillDisagrees(t *testing.T) {
	sh := metadata.Show{Source: "tmdb", Name: "Show", Year: 2020, Episodes: []metadata.Episode{
		{Season: 1, Number: 1, Name: "Exodus"}, {Season: 1, Number: 2, Name: "Hard Vacuum"}}}
	vids := []library.AdoptVideo{{Path: "Show (2020)/s01/Show - S01E01 - Hard Vacuun [WEBDL-1080p].mkv", Size: 10}}
	fs := mapEpisodeFiles(vids, sh, "aired")
	if len(fs) != 1 || len(fs[0].Episodes) != 0 || fs[0].Check != checkDisagree {
		t.Fatalf("got %+v, want left alone as a disagreement", fs)
	}
	if r := leftoverReason(fs[0], 0); r != "name_disagrees" {
		t.Errorf("reason %q, want name_disagrees", r)
	}
}

// A file the other files of its season left alone says so, not that its
// episode is missing from the list.
func TestLeftoverReasonSeasonNumberedOtherwise(t *testing.T) {
	for _, why := range []string{
		"in season 5 more files' episode names disagree with their numbers (6) than agree (3), so the numbers follow another layout; place it by hand",
		"in season 5 other files' episode names put them on other episodes than their numbers, so this file's numbers alone place nothing; place it by hand",
	} {
		if r := leftoverReason(library.AdoptEpisodeFile{Why: why}, 0); r != "season_numbered_otherwise" {
			t.Errorf("%q -> %q, want season_numbered_otherwise", why, r)
		}
	}
}
