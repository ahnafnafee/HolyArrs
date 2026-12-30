package sources

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Source's id only takes a release on its own when the import would accept a
// file of that name (#2843).
func TestIDMatch_OnlyWhatImportAccepts(t *testing.T) {
	year := 2007
	film := mediafiles.Title{ID: 1, Kind: "movie", Name: "Fantastic Four: Rise of the Silver Surfer", Year: &year, Aliases: []string{"Les 4 Fantastiques et le Surfer d'argent"}}
	ninjago := 2016
	lego := mediafiles.Title{ID: 2, Kind: "movie", Name: "Day of the Departed", Year: &ninjago}
	for _, c := range []struct {
		ti   mediafiles.Title
		name string
		want releasename.Conf
		lib  []mediafiles.TitleRef
	}{
		{film, "RiffTrax Fantastic 4 1080p WEB-DL-GRP", releasename.Guess, nil},
		{lego, "LEGO.Ninjago.Day.of.the.Departed.2016.1080p.WEB-DL-GRP", releasename.Guess, nil},
		{film, "Les.Quatre.Fantastiques.2007.FRENCH.1080p.BluRay-GRP", releasename.Sure, nil},
		{film, "Les.Quatre.Fantastiques.2007.MULTi.1080p.BluRay-GRP", releasename.Sure, nil},
		{film, "Les.Quatre.Fantastiques.2005.FRENCH.1080p.BluRay-GRP", releasename.Guess, nil},
		{film, "Les.Quatre.Fantastiques.FRENCH.1080p.BluRay-GRP", releasename.Guess, nil},
		{film, "Les.Quatre.Fantastiques.2007.1080p.BluRay.Multi-Subs-GRP", releasename.Guess, nil},
		{film, "Les.Quatre.Fantastiques.2007.FRENCH.1080p.BluRay-GRP", releasename.Guess, []mediafiles.TitleRef{{ID: 9, Name: "Les Quatre Fantastiques", Year: 2007}}},
		{film, "Fantastic.Four.Rise.of.the.Silver.Surfer.2007.1080p.BluRay-GRP", releasename.Sure, nil},
		{film, "Les.4.Fantastiques.et.le.Surfer.d'argent.2007.FRENCH.1080p-GRP", releasename.Sure, nil},
	} {
		ref := &mediafiles.TitleRef{ID: c.ti.ID, Name: c.ti.Name, Kind: c.ti.Kind}
		if m := idMatch(c.ti, ref, Item{Title: c.name}, c.lib); m.Conf != c.want || m.Title == nil {
			t.Errorf("%s: %v %s, want %v", c.name, m.Conf, m.Detail, c.want)
		}
	}
}

// An automatic search does not fetch a release only the Source's id puts on the
// movie; it stays listed for the movie, and a person can still choose it.
func TestSearchSlot_IDOnlyNameNotGrabbed(t *testing.T) {
	riff := "RiffTrax.Fantastic.4.1080p.WEB-DL.x264-GRP"
	site := &idSite{byID: []string{riff}, attrs: `<torznab:attr name="imdbid" value="tt15239678"/>`}
	srv := serve(t, site.handler)
	f := seed(t, srv.URL+"/api")
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET digital_date = ?`, database.FormatTime(time.Now().AddDate(-1, 0, 0)))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	rel := relByName(t, f, riff)
	if rel.State != "refused" || !slices.Contains(rel.MatchedSlotIDs, f.slotID) || !mediafiles.MatchedByID(rel) {
		t.Fatalf("state %s slots %v verdict %v", rel.State, rel.MatchedSlotIDs, rel.Verdict)
	}
	var taken int
	if err := f.s.Read().QueryRow(`SELECT count(*) FROM slots WHERE state IN ('chosen','grabbing','held')`).Scan(&taken); err != nil || taken != 0 {
		t.Fatalf("%d slots taken, %v", taken, err)
	}
	if _, err := sr.Choose(context.Background(), rel.ID, 0, true, domain.Actor{Kind: "user", ID: 1}); err != nil {
		t.Fatalf("choose anyway: %v", err)
	}
}

// A Version's audio language is not met by a "Dubbed" name's assumed original.
func TestDubbedDoesNotMeetVersionOriginal(t *testing.T) {
	p := releasename.Parse("The.Lantern.Keepers.2021.Dubbed.1080p.WEB-DL-GRP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"ja"}, "ja", p, mediafiles.Verdict{Passed: true, Outcome: "chosen"}, false); v.Passed {
		t.Fatalf("%+v", v)
	}
	// A need of English and Japanese misses the Japanese too.
	if v := audioChoiceVerdict([]string{"en", "ja"}, "ja", p, mediafiles.Verdict{Passed: true, Outcome: "chosen"}, false); v.Passed {
		t.Fatalf("%+v", v)
	}
}

// An automatic search takes a local name by the Source's id, unless another
// movie of the library has that name.
func TestSearchSlot_LocalNameByID(t *testing.T) {
	const local = "Dune.Le.Second.Volet.2024.MULTi.1080p.WEB-DL.x264-GRP"
	for _, taken := range []bool{false, true} {
		site := &idSite{byID: []string{local}, attrs: `<torznab:attr name="imdbid" value="tt15239678"/>`}
		srv := serve(t, site.handler)
		f := seed(t, srv.URL+"/api")
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			if _, err := tx.Exec(`UPDATE titles SET digital_date = ?`, database.FormatTime(time.Now().AddDate(-1, 0, 0))); err != nil || !taken {
				return err
			}
			year := 2024
			_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "movie", MetadataSource: "tmdb", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Name: "Dune Le Second Volet", SortName: "Dune Le Second Volet", Year: &year, SourceIDs: map[string]string{"tmdb": "9"},
				Aliases: []string{}, Genres: []string{}, MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}, domain.System)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
		if rel := relByName(t, f, local); (rel.State == "refused") != taken {
			t.Errorf("taken %v: %s %v", taken, rel.State, rel.Verdict)
		}
	}
}
