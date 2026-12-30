package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A search for "Boe" takes a "Boe" release that gives no year although "Bø"
// is in the Library too; a search for "Bø" leaves it for a person.
func TestNoYearNameWrittenOutIsNotShared(t *testing.T) {
	for _, c := range []struct {
		searched, other, release string
		want                     bool
	}{
		{"Boe", "Bø", "[Grp] Boe [BD][1080p][x264]", true},
		{"Bø", "Boe", "[Grp] Boe [BD][1080p][x264]", false},
		{"Boe", "Boe", "[Grp] Boe [BD][1080p][x264]", false},
		{"Dune", "Dune Returns", "Dune [1080p] Returns", false},
	} {
		f := seed(t, "http://127.0.0.1:1/api")
		err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE titles SET name = ?, sort_name = ?", c.searched, c.searched); err != nil {
				return err
			}
			ti := &mediafiles.Title{Kind: "movie", GateDriver: "none", Name: c.other, SortName: c.other, Year: ptr(1999),
				Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
				MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}
			_, err := database.Insert(tx, "titles", ti, domain.System)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		sr := &Searcher{Store: f.s}
		sl, err := sr.loadSlot(context.Background(), f.slotID)
		if err != nil {
			t.Fatal(err)
		}
		sl.searched = true
		all := []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: c.release, Protocol: "torrent", Size: 8 << 30}}}
		_, vs, err := sr.judgeAll(context.Background(), sl, all, true, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if vs[0].Passed != c.want {
			t.Errorf("search for %q beside %q: taken %v, want %v: %+v", c.searched, c.other, vs[0].Passed, c.want, vs[0].Reasons)
		}
	}
}
