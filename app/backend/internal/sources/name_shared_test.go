package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1977: a name with no year is taken for the movie a search was for, unless
// another Title shares the name; a feed never takes it on the name alone.
func TestNoYearNameTakenOnlyBySearch(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	sr := &Searcher{Store: f.s}
	c, err := sr.loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	all := []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: "[Grp] Dune Part Two [BD][1080p][x264]", Protocol: "torrent", Size: 8 << 30}}}
	judge := func(searched bool) mediafiles.Verdict {
		t.Helper()
		c.searched = searched
		_, vs, err := sr.judgeAll(context.Background(), c, all, true, false, false)
		if err != nil {
			t.Fatal(err)
		}
		return vs[0]
	}
	if v := judge(false); v.Passed || !verdictHas(v, "pick the Title by hand") {
		t.Fatalf("feed took a name with no year: %+v", v.Reasons)
	}
	if v := judge(true); !v.Passed || !verdictHas(v, "the search was for this movie") {
		t.Fatalf("search refused its own movie: %+v", v.Reasons)
	}
	// "The Dune Part Two" is not written like the Title: stays a hand pick.
	all[0].item.Title = "[Grp] The Dune Part Two [BD][1080p][x264]"
	if v := judge(true); v.Passed {
		t.Fatalf("a name with an article the Title lacks was taken: %+v", v.Reasons)
	}
	all[0].item.Title = "[Grp] Dune Part Two [BD][1080p] [Returns]"
	if v := judge(true); v.Passed {
		t.Fatalf("a loose bracketed word after the tags was taken: %+v", v.Reasons)
	}
	all[0].item.Title = "Dune Part Two (BDRip 1080p x264)(Dual Audio)[sxales]"
	if v := judge(true); !v.Passed {
		t.Fatalf("a glued group bracket stopped the pick: %+v", v.Reasons)
	}
	all[0].item.Title = "[Grp] Dune Part Two [BD][1080p][x264]"
	err = f.s.Write(context.Background(), func(tx *sql.Tx) error {
		ti := &mediafiles.Title{Kind: "show", GateDriver: "none", Name: "Dune: Part Two", SortName: "dune part two", Year: ptr(2031),
			Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}
		_, err := database.Insert(tx, "titles", ti, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if v := judge(true); v.Passed || !verdictHas(v, "is also called that") {
		t.Fatalf("a name two Titles share was taken: %+v", v.Reasons)
	}
}
