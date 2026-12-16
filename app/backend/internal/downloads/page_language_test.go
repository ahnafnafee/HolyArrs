package downloads

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// The Downloads list names episodes in the page language, renamed shows too.
func TestLocalEpisodes(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db := s.Read()
	asked := ""
	a := &Web{Metadata: struct{ metadata.Provider }{}, SeasonNames: func(_ context.Context, _ metadata.Provider, tmdb, lang string, _ []int) map[[2]int]string {
		asked = tmdb + " " + lang
		return map[[2]int]string{{3, 8}: "Tormenta de frente"}
	}}
	slots := map[int64]slotInfo{1: {titleID: 7, kind: "show", full: true, line: EpisodeLine{Season: 3, Episode: 8, Name: "Storm Front"}}}
	r := httptest.NewRequest("GET", "/", nil)
	a.localEpisodes(r, db, slots)
	if slots[1].line.Name != "Storm Front" || asked != "" {
		t.Fatal("an English page keeps the stored names")
	}
	ti := &mediafiles.Title{Kind: "show", GateDriver: "none", Name: "x", SortName: "x", Aliases: []string{}, SourceIDs: map[string]string{"tmdb": "100"},
		MetadataSource: "tmdb", NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := database.Insert(tx, "titles", ti, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE titles SET custom_name = 'Mine' WHERE id = ?", ti.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slots[1] = slotInfo{titleID: ti.ID, kind: "show", full: true, line: slots[1].line}
	r.Header.Set("X-HolyArrs-Language", "es")
	a.localEpisodes(r, db, slots)
	if slots[1].line.Name != "Tormenta de frente" || asked != "100 es" {
		t.Fatalf("got %q, asked %q", slots[1].line.Name, asked)
	}
}
