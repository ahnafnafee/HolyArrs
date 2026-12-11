package importer

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const thingRel = "The Thing (1982) UHD to SDR) [1080p x264 ITA DTS 5.1 ENG DTS 5.1 Sub ITA ENG] [P&C] Carpenter"

const thingFile = "La Cosa (The Thing) (Carpenter,1982) (UHD to SDR) (UHDRip - 1080p x264 - ITA DTS 5.1 ENG DTS 5.1 SubITA SubENG).mkv"

// A file named by a local title with the movie's own name in brackets, and
// the movie's year, is the movie the download was grabbed for.
func TestPlanGrabbedMovieNameInBrackets(t *testing.T) {
	tg := target(t.TempDir())
	tg.TitleName, tg.Aliases, tg.Year, tg.ReleaseName = "The Thing", nil, 1982, thingRel
	plan := func(name string, tg Target) mediafiles.PlanStep {
		return Plan([]Candidate{{Path: filepath.Join("/dl", name), Size: 1000}}, tg)[0]
	}
	if s := plan(thingFile, tg); s.Method != "hardlink" || s.Confidence != 0.7 {
		t.Fatalf("name in brackets: %s %v", s.Method, s.Why)
	}
	for _, name := range []string{
		"La Cosa (The Thing) (2011) 1080p.mkv",            // another year
		"La Cosa (The Thing) 1080p.mkv",                   // no year at all
		"The Thing Called Love (1982) 1080p.mkv",          // the name is not set apart
		"La Cosa (The Thing From Another World) 1982.mkv", // the brackets hold another name
	} {
		if s := plan(name, tg); s.Method == "hardlink" {
			t.Errorf("%s was placed: %+v", name, s)
		}
	}
	tg.ReleaseName = ""
	if s := plan(thingFile, tg); s.Method == "hardlink" {
		t.Errorf("no grab: %+v", s)
	}
}

// The same for a show's files: the grab and the bracketed name say the show,
// the file says the episode.
func TestPlanGrabbedShowNameInBrackets(t *testing.T) {
	tgt := dragonTarget()
	plan := func(name string, tgt ShowTarget) mediafiles.PlanStep {
		return PlanEpisodes([]Candidate{{Path: "/dl/pack/" + name, Size: 1}}, tgt)[0]
	}
	name := "La Casa del Drago (House of the Dragon).S03E08.1080p.mkv"
	if s := plan(name, tgt); s.Method != "hardlink" || len(s.TargetSlotIDs) != 1 || s.TargetSlotIDs[0] != 38 {
		t.Fatalf("name in brackets: %s %v", s.Method, s.Why)
	}
	for _, other := range []string{
		"La Casa di Carta (Money Heist).S03E08.1080p.mkv",
		"Other Show.S03E08.(House of the Dragon).1080p.mkv", // after the episode: not the show's name
	} {
		if s := plan(other, tgt); s.Method == "hardlink" {
			t.Errorf("%s was placed: %+v", other, s)
		}
	}
	tgt.ReleaseName = ""
	if s := plan(name, tgt); s.Method == "hardlink" {
		t.Errorf("no grab: %+v", s)
	}
}

// A local name with the movie's year is the grabbed movie, as in Radarr,
// unless it is another movie in the library or another year.
func TestPlanGrabbedMovieLocalNameOnly(t *testing.T) {
	tg := target(t.TempDir())
	tg.TitleName, tg.Aliases, tg.Year, tg.ReleaseName = "The Thing", nil, 1982, thingRel
	plan := func(name string) mediafiles.PlanStep {
		return Plan([]Candidate{{Path: filepath.Join("/dl", name), Size: 1000}}, tg)[0]
	}
	if s := plan("La Cosa (1982) 1080p.mkv"); s.Method != "hardlink" || s.Confidence != 0.7 {
		t.Fatalf("local name: %s %v", s.Method, s.Why)
	}
	tg.Others = []mediafiles.TitleRef{{ID: 9, Name: "Blade Runner", Year: 1982}, {ID: 10, Name: "La Cosa", Year: 1982}}
	for _, name := range []string{"Blade Runner (1982) 1080p.mkv", "La Cosa (1982) 1080p.mkv", "La Cosa (1983) 1080p.mkv"} {
		if s := plan(name); s.Method == "hardlink" {
			t.Errorf("%s was placed: %+v", name, s)
		}
	}
	tg.Others = nil
	two := []Candidate{{Path: "/dl/La Cosa (1982) 1080p.mkv", Size: 1000}, {Path: "/dl/La Cosa (1982) 720p.mkv", Size: 900}}
	for _, s := range Plan(two, tg) {
		if s.Method == "hardlink" {
			t.Errorf("two videos: %+v", s)
		}
	}
}

// A bracketed name that is another show in the library is refused.
func TestPlanGrabbedShowBracketNamesAnother(t *testing.T) {
	tgt := dragonTarget()
	tgt.Others = []mediafiles.TitleRef{{ID: 5, Name: "La Casa del Drago", Kind: "show"}}
	if s := PlanEpisodes([]Candidate{{Path: "/dl/p/La Casa del Drago (House of the Dragon).S03E08.mkv", Size: 1}}, tgt)[0]; s.Method == "hardlink" {
		t.Errorf("placed: %+v", s)
	}
}

// The whole way through: a grabbed file under a local name is placed, and
// stays for a hand match when that name is another movie in the library.
func TestImportGrabbedMovieLocalName(t *testing.T) {
	w, _, _ := upgradeWorld(t, "Duna.Parte.Due.2024.1080p.WEB.H264", relName, "")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, true, domain.System)
	if err != nil || len(imp.Plan) == 0 || imp.Plan[0].Method != "hardlink" {
		t.Fatalf("local name: %v %+v", err, imp)
	}
	err = w.s.Write(context.Background(), func(tx *sql.Tx) error {
		ti := &mediafiles.Title{Kind: "movie", GateDriver: "none", Name: "Duna Parte Due", SortName: "duna parte due", Year: ptr(2024), Aliases: []string{},
			SourceIDs: map[string]string{}, MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "released", State: "active"}
		_, err := database.Insert(tx, "titles", ti, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	imp, err = (&Importer{Store: w.s}).Import(context.Background(), w.dlID, true, domain.System)
	if err != nil || len(imp.Plan) == 0 || imp.Plan[0].Method == "hardlink" {
		t.Fatalf("another movie in the library: %v %+v", err, imp)
	}
}
