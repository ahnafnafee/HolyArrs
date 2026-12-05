package importer

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const dragonRel = "House.of.the.Dragon.S03E08.Der.Verrat.von.Stolperstadt.German.DL.1080p.BluRay.x264-TV4A"

func dragonTarget() ShowTarget {
	ns := mediafiles.NamingDefaults()
	ns.RenameOnImport = true
	return ShowTarget{LibraryPath: "/lib", FolderName: "House of the Dragon (2022)", Show: mediafiles.TitleRef{Name: "House of the Dragon", Year: 2022},
		Order: mediafiles.OrderAired, Naming: &ns, ReleaseName: dragonRel,
		Episodes: []Episode{{Ref: mediafiles.EpisodeRef{ItemID: 8, Season: 3, Episode: 8}, Name: "Eight", SlotID: 38, Wanted: true}}}
}

// The group leads the file name with itself and glues the show's words
// together, dropping "of the". The grab names the show, the file the episode.
func TestPlanGrabbedShowFileGluesTheName(t *testing.T) {
	file := "/dl/" + dragonRel + "/tv4a-housedragon.s03e08-1080p.mkv"
	s := PlanEpisodes([]Candidate{{Path: file, Size: 1}}, dragonTarget())[0]
	if s.Method != "hardlink" || len(s.TargetSlotIDs) != 1 || s.TargetSlotIDs[0] != 38 || !strings.Contains(s.TargetPath, "S03E08") {
		t.Fatalf("glued name: %s %v", s.Method, s.Why)
	}
	// Without a grab the glued name alone does not vouch for the show.
	tgt := dragonTarget()
	tgt.ReleaseName = ""
	if s := PlanEpisodes([]Candidate{{Path: file, Size: 1}}, tgt)[0]; s.Method == "hardlink" {
		t.Fatalf("no grab: %+v", s)
	}
}

// A glued or group-led name that is another show's stays refused, grab or not.
func TestPlanGrabbedShowFileNamingAnotherShowRefused(t *testing.T) {
	for _, name := range []string{"tv4a-gameofthrones.s03e08-1080p.mkv", "tv4a-housewives.s03e08-1080p.mkv", "tv4a-house.of.cards.s03e08-1080p.mkv"} {
		if s := PlanEpisodes([]Candidate{{Path: "/dl/" + dragonRel + "/" + name, Size: 1}}, dragonTarget())[0]; s.Method == "hardlink" {
			t.Errorf("%s was placed: %+v", name, s)
		}
	}
}

func TestGluedOf(t *testing.T) {
	name := mediafiles.FoldWords("House of the Dragon")
	for word, want := range map[string]bool{"housedragon": true, "houseofthedragon": true, "house": false, "housedragonfire": false, "dragonhouse": false, "housedragons": false, "housewives": false, "thehouse": false} {
		if got := gluedOf(name, word); got != want {
			t.Errorf("%s: %v", word, got)
		}
	}
	for name, word := range map[string]string{"Toy Story 3": "toystory", "The Godfather Part II": "thegodfather", "Rocky IV": "rocky"} {
		if gluedOf(mediafiles.FoldWords(name), word) {
			t.Errorf("%s passed as %s", word, name)
		}
	}
}

// A single-file torrent: the file sits in the save folder, so no job folder
// names the movie, and the file's name is in another alphabet or glued. The
// grabbed release names it.
func TestPlanGrabbedMovieFileNameDiffers(t *testing.T) {
	dir := t.TempDir()
	tg := target(t.TempDir())
	tg.ReleaseName = relName
	for _, name := range []string{"Дюна.Часть.вторая.2024.1080p.mkv", "holyarrs-duneparttwo.2024.1080p.mkv", "duneparttwo.1080p.mkv"} {
		s := Plan([]Candidate{{Path: filepath.Join(dir, name), Size: 1000}}, tg)[0]
		if s.Method != "hardlink" || s.Confidence != 0.7 || !strings.Contains(s.Why[0], "grabbed for") {
			t.Errorf("%s: %s %v", name, s.Method, s.Why)
		}
	}
}

// The grab never vouches for a file that names another movie, for two
// videos where it cannot tell which one it is, or with no grab at all.
func TestPlanGrabbedMovieGuards(t *testing.T) {
	dir := t.TempDir()
	tg := target(t.TempDir())
	tg.ReleaseName = relName
	for _, name := range []string{"Arrival.2016.1080p.mkv", "holyarrs-arrival.1080p.mkv", "Dune.1984.1080p.mkv", "Dune.1080p.mkv", "holyarrs-dune.1080p.mkv", "Дюна.1984.1080p.mkv"} {
		if s := Plan([]Candidate{{Path: filepath.Join(dir, name), Size: 1000}}, tg)[0]; s.Method == "hardlink" {
			t.Errorf("%s was placed: %+v", name, s)
		}
	}
	two := []Candidate{{Path: filepath.Join(dir, "Дюна.2024.1080p.mkv"), Size: 1000}, {Path: filepath.Join(dir, "Дюна.2024.720p.mkv"), Size: 900}}
	for _, s := range Plan(two, tg) {
		if s.Method == "hardlink" {
			t.Errorf("two videos: %+v", s)
		}
	}
	tg.ReleaseName = ""
	if s := Plan([]Candidate{{Path: filepath.Join(dir, "Дюна.2024.1080p.mkv"), Size: 1000}}, tg)[0]; s.Method == "hardlink" {
		t.Errorf("no grab: %+v", s)
	}
	// A movie that has a name in that alphabet was compared already.
	tg.ReleaseName, tg.Aliases = relName, []string{"Дюна: Часть вторая"}
	if s := Plan([]Candidate{{Path: filepath.Join(dir, "Чужой.2024.1080p.mkv"), Size: 1000}}, tg)[0]; s.Method == "hardlink" {
		t.Errorf("another name in its alphabet: %+v", s)
	}
}

// The whole way through: the import reads the grabbed release for a movie.
func TestImportGrabbedMovieFileInAnotherAlphabet(t *testing.T) {
	w, _, _ := upgradeWorld(t, "Дюна.Часть.вторая.2024.1080p.WEB.H264", relName, "")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import: %v %+v", err, imp)
	}
}

// A release grabbed for episodes its name numbers differently (another
// episode order) imports into the picked episodes when it holds at least as
// many as were picked, never when more were picked than it holds.
func TestPlanGrabbedDoubleForOneEpisode(t *testing.T) {
	ep := func(n int) Episode {
		return Episode{Ref: mediafiles.EpisodeRef{ItemID: int64(n), Season: 3, Episode: n, Absolute: 100 + n}, SlotID: int64(n), Wanted: true}
	}
	for _, c := range []struct {
		name, rel string
		picked    []int
		want      []int64
	}{
		{"double for one (#1247)", "Some.Show.S02E40-E41.1080p.WEB-DL.x264-GRP", []int{47}, []int64{47}},
		{"double for two", "Some.Show.S02E40-E41.1080p.WEB-DL.x264-GRP", []int{47, 48}, []int64{47, 48}},
		{"double for three", "Some.Show.S02E40-E41.1080p.WEB-DL.x264-GRP", []int{47, 48, 49}, nil},
		{"single for one", "Some.Show.S02E40.1080p.WEB-DL.x264-GRP", []int{47}, []int64{47}},
		{"single for two", "Some.Show.S02E40.1080p.WEB-DL.x264-GRP", []int{47, 48}, nil},
		{"running-number double for one", "[GRP] Some Show - 40-41 [1080p]", []int{47}, []int64{47}},
	} {
		tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Some Show (2000)", Show: mediafiles.TitleRef{Name: "Some Show", Year: 2000},
			Order: mediafiles.OrderAired, ReleaseName: c.rel}
		for _, n := range c.picked {
			tgt.Episodes = append(tgt.Episodes, ep(n))
		}
		// An episode not grabbed for stays out of the import.
		other := ep(60)
		other.Wanted = false
		tgt.Episodes = append(tgt.Episodes, other)
		s := PlanEpisodes([]Candidate{{Path: "/dl/" + c.rel + "/" + c.rel + ".mkv", Size: 1}}, tgt)[0]
		if c.want == nil {
			if s.Method == "hardlink" {
				t.Errorf("%s: placed %+v", c.name, s)
			}
			continue
		}
		if s.Method != "hardlink" || !slices.Equal(s.TargetSlotIDs, c.want) {
			t.Errorf("%s: %s %v %v", c.name, s.Method, s.TargetSlotIDs, s.Why)
		}
	}
}
