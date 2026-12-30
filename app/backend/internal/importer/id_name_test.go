package importer

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const idReason = `{"reasons":[{"step":"match","rule":"source_id","effect":"pass"}]}`

const (
	frenchRel = "Dune.Deuxieme.Partie.2024.FRENCH.1080p.WEB.H264-GRP"
	riffRel   = "RiffTrax.Dune.2.1080p.WEB-DL.x264-GRP"
)

// A grab for "Dune: Part Two" (2024) by the Source's id takes a local name with
// the movie's year, and a person who chose the release vouches for any name. A
// file that says it is something else waits for a person (#2843).
func TestPlanVouched(t *testing.T) {
	const live, pack = "RiffTrax.Dune.Live.2016.1080p.WEB-DL.x264-GRP", "Dune.Integrale.2024.MULTi.1080p.WEB.H264-GRP"
	others := []mediafiles.TitleRef{{ID: 2, Name: "Kung Fu Panda 4", Year: 2024}, {ID: 3, Name: "Dune", Year: 2021}, {ID: 4, Name: "Dune", Year: 1984}}
	id, hand := Target{byID: true}, Target{byHand: true}
	for _, c := range []struct {
		why   string
		by    Target
		rel   string
		takes bool
		files []string
	}{
		{"a local name", id, frenchRel, true, []string{frenchRel + ".mkv"}},
		{"in its folder", id, frenchRel, true, []string{frenchRel + "/" + frenchRel + ".mkv"}},
		{"a scrambled file", id, frenchRel, true, []string{frenchRel + "/8f3a9c2b7d1e4f6a.mkv"}},
		{"neither id nor hand", Target{}, frenchRel, false, []string{frenchRel + ".mkv"}},
		{"another year", id, "Dune.Deuxieme.Partie.2021.FRENCH.1080p-GRP", false, []string{"Dune.Deuxieme.Partie.2021.FRENCH.1080p-GRP.mkv"}},
		{"two films", id, pack, false, []string{pack + "/Dune.Premiere.Partie.2021.MULTi.mkv", pack + "/Dune.Deuxieme.Partie.MULTi.mkv"}},
		{"a file of another year", id, frenchRel, false, []string{frenchRel + "/Dune.Deuxieme.Partie.2021.FRENCH.mkv"}},
		{"a file with another name", id, frenchRel, false, []string{frenchRel + "/Le.Grand.Voyage.FRENCH.mkv"}},
		{"a file with another name of one word", id, frenchRel, false, []string{frenchRel + "/Interstellar.1080p.mkv"}},
		{"an episode", id, frenchRel, false, []string{frenchRel + "/Chernobyl.S01E01.1080p.mkv"}},
		{"a file of another movie in the library", id, frenchRel, false, []string{frenchRel + "/Kung.Fu.Panda.4.2024.FRENCH.mkv"}},
		{"a scrambled file in the folder of another movie", id, frenchRel, false, []string{"Kung.Fu.Panda.4.2024.FRENCH/8f3a9c2b7d1e4f6a.mkv"}},
		{"another alphabet", id, "Дюна.Часть.вторая.2024.1080p.WEB-DL-GRP", true, []string{"Дюна.Часть.вторая.2024.1080p.WEB-DL-GRP.mkv"}},
		{"a French name for a French movie", Target{byID: true, OriginalLanguage: "fr"}, frenchRel, false, []string{frenchRel + ".mkv"}},
		{"a MULTi name for a French movie", Target{byID: true, OriginalLanguage: "fr"}, "Dune.Deuxieme.Partie.2024.MULTi.1080p-GRP", false, []string{"Dune.Deuxieme.Partie.2024.MULTi.1080p-GRP.mkv"}},
		{"a German name for a French movie", Target{byID: true, OriginalLanguage: "fr"}, "Der.Wuestenplanet.2024.GERMAN.1080p-GRP", true, []string{"Der.Wuestenplanet.2024.GERMAN.1080p-GRP.mkv"}},
		{"another work", id, riffRel, false, []string{riffRel + ".mkv"}},
		{"by hand, another work", hand, riffRel, true, []string{riffRel + ".mkv"}},
		{"by hand, another year", hand, live, true, []string{live + ".mkv"}},
		{"by hand, the movie's year in the file", hand, riffRel, true, []string{"RiffTrax.Dune.2.2024.1080p.mkv"}},
		{"by hand, a short file name", hand, riffRel, true, []string{riffRel + "/grp-rtd2.1080p.mkv"}},
		{"by hand, a file with another name", hand, "Dune.Part.Two.2024.1080p.WEB.H264-GRP", false, []string{"x/Dune.Part.One.1080p.mkv"}},
		{"by hand, an episode", hand, riffRel, false, []string{riffRel + "/Some.Show.S01E02.mkv"}},
		{"by hand, a file of another movie in the library", hand, riffRel, false, []string{riffRel + "/Kung.Fu.Panda.4.mkv"}},
		{"by hand, one of two movies of that name", hand, "Dune.2021.1080p.BluRay-GRP", false, []string{"Dune.1080p.mkv"}},
	} {
		tg := c.by
		tg.TitleID, tg.TitleName, tg.Year, tg.ReleaseName, tg.Others = 1, "Dune: Part Two", 2024, c.rel, others
		var cands []Candidate
		for i, f := range c.files {
			cands = append(cands, Candidate{Path: "/dl/" + f, Size: 1000 + int64(i)})
		}
		takes := false
		for _, s := range Plan(cands, tg) {
			takes = takes || s.Method == "hardlink"
		}
		if takes != c.takes {
			t.Errorf("%s: takes %v", c.why, takes)
		}
	}
}

// The whole import reads the id and the hand pick from what the search stored.
func TestImportVouched(t *testing.T) {
	for _, c := range []struct {
		why, rel, verdict string
		byHand, done      bool
	}{
		{"by id", frenchRel, idReason, false, true},
		{"no id", frenchRel, "{}", false, false},
		{"by hand", riffRel, "{}", true, true},
	} {
		t.Run(c.why, func(t *testing.T) {
			t.Parallel()
			w := setup(t)
			ctx := context.Background()
			write(t, filepath.Join(w.dl, c.rel+".mkv"), 2048)
			sentByHolyArrs(t, w)
			var relID int64
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				for _, q := range []string{
					"UPDATE releases SET name = '" + c.rel + "', verdict = '" + c.verdict + "'",
					"UPDATE titles SET name = 'Dune: Part Two', year = 2024",
					"UPDATE versions SET folder_name = 'Dune Part Two (2024)'",
					`UPDATE downloads SET files_seen = '[{"name":"` + c.rel + `.mkv","size":2048}]'`,
				} {
					if _, err := tx.Exec(q); err != nil {
						return err
					}
				}
				return tx.QueryRow("SELECT release_id FROM downloads WHERE id = ?", w.dlID).Scan(&relID)
			}); err != nil {
				t.Fatal(err)
			}
			if c.byHand {
				if err := w.s.AddEvent(ctx, &database.Event{Kind: "release_chosen_by_hand", Data: map[string]any{"release_id": relID}}); err != nil {
					t.Fatal(err)
				}
			}
			imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var sl mediafiles.Slot
			if err := mediafiles.LoadSlot(ctx, w.s.Read(), w.slotID, &sl); err != nil {
				t.Fatal(err)
			}
			if (imp.State == "done") != c.done || (sl.State == mediafiles.SlotInLibrary) != c.done {
				t.Fatalf("import %s, slot %s, plan %+v", imp.State, sl.State, imp.Plan)
			}
		})
	}
}
