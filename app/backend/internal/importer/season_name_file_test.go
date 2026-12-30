package importer

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	bloodWar     = "[Knight-Subs] Bleach Thousand-Year Blood War - E42 - Son of Darkness (1080p CR WEB-DL)"
	bloodWarV2   = "[Knight-Subs] Bleach Thousand-Year Blood War - E42v2 - Son of Darkness (1080p CR WEB-DL)"
	bloodWarDash = "[SubsPlease] Bleach - Thousand-Year Blood War - 42v2 (1080p) [ABCD1234]"
)

// bleach has a season with a name of its own, and an episode whose running
// number is that season's episode number.
func bleach(release string, wanted int64, aliases ...string) ShowTarget {
	t := ShowTarget{LibraryPath: "/lib", FolderName: "Bleach", ReleaseName: release, Order: mediafiles.OrderAired,
		Show: mediafiles.TitleRef{ID: 1, Name: "Bleach", Aliases: aliases, SeasonNames: map[int]string{17: "Thousand-Year Blood War"}},
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 1, Season: 2, Episode: 22, Absolute: 42}, SlotID: 222},
			{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 3, Episode: 1, Absolute: 60}, SlotID: 301},
			{Ref: mediafiles.EpisodeRef{ItemID: 3, Season: 17, Episode: 41, Absolute: 407}, SlotID: 1741},
			{Ref: mediafiles.EpisodeRef{ItemID: 4, Season: 17, Episode: 42, Absolute: 408}, SlotID: 1742},
		}}
	for i := range t.Episodes {
		t.Episodes[i].Wanted = t.Episodes[i].SlotID == wanted
	}
	return t
}

// A file that names its season by the season's name lands on that season's
// episode, as search reads the same name, whatever the grab was called.
func TestPlanEpisodesReadsSeasonNames(t *testing.T) {
	for _, aliases := range [][]string{nil, {"Bleach Thousand-Year Blood War"}} {
		for _, file := range []string{bloodWar, bloodWarV2, bloodWarDash} {
			for _, release := range []string{file, "Bleach S17E42 1080p WEB-DL-Knight", ""} {
				tgt := bleach(release, 1742, aliases...)
				s := PlanEpisodes([]Candidate{{Path: "/dl/x/" + file + ".mkv", Size: 1}}, tgt)[0]
				if s.Method != "hardlink" || !slices.Equal(s.TargetSlotIDs, []int64{1742}) || !strings.Contains(s.TargetPath, "S17E42") {
					t.Errorf("aliases %v, release %q, file %q: %s %v %s %v", aliases, release, file, s.Method, s.TargetSlotIDs, s.TargetPath, s.Why)
				}
			}
		}
	}
}

func TestPlanEpisodesSeasonNamesStillRefuse(t *testing.T) {
	alias := "Bleach Thousand-Year Blood War"
	otherShow := bleach("Bleach S17E42 1080p WEB-DL-Knight", 1742)
	otherShow.Others = []mediafiles.TitleRef{{ID: 9, Name: alias, Kind: "show"}}
	for _, tc := range []struct {
		name, file string
		tgt        ShowTarget
	}{
		{"another show", "[Knight-Subs] Naruto Thousand-Year Blood War - E42 (1080p)", bleach("Bleach S17E42 1080p WEB-DL-Knight", 1742)},
		{"another show of the library has that name", bloodWar, otherShow},
		{"an episode not wanted", strings.Replace(bloodWar, "E42", "E41", 1), bleach("Bleach S17E42 1080p WEB-DL-Knight", 1742)},
		{"an episode not wanted, by alias", strings.Replace(bloodWar, "E42", "E41", 1), bleach("Bleach S17E42 1080p WEB-DL-Knight", 1742, alias)},
	} {
		if s := PlanEpisodes([]Candidate{{Path: "/dl/x/" + tc.file + ".mkv", Size: 1}}, tc.tgt)[0]; s.Method == "hardlink" {
			t.Errorf("%s: placed on %v %v", tc.name, s.TargetSlotIDs, s.Why)
		}
	}
}

// A number the named season does not have is still a running number, and a
// season the name does give stands.
func TestPlanEpisodesAliasKeepsOtherNumbers(t *testing.T) {
	alias := "Bleach Thousand-Year Blood War"
	for file, slot := range map[string]int64{
		"[Grp] Bleach Thousand-Year Blood War - 60 (1080p)":   301,
		"Bleach.Thousand-Year.Blood.War.S02E22.1080p.WEB-GRP": 222,
		"Bleach.Thousand-Year.Blood.War.S01E42.1080p.WEB-GRP": 1742,
	} {
		s := PlanEpisodes([]Candidate{{Path: "/dl/x/" + file + ".mkv", Size: 1}}, bleach("", slot, alias))[0]
		if s.Method != "hardlink" || !slices.Equal(s.TargetSlotIDs, []int64{slot}) {
			t.Errorf("%q: %s %v %v, want slot %d", file, s.Method, s.TargetSlotIDs, s.Why, slot)
		}
	}
}

// seasonNamedRising gives the show of w's only season a name of its own.
func seasonNamedRising(t *testing.T, w showWorld) { seasonNamed(t, w, 1, "Rising") }

func seasonNamed(t *testing.T, w showWorld, n int, name string) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "parts", &mediafiles.Part{TitleID: 1, Kind: "season", Number: &n, Name: name, SourceIDs: map[string]string{},
			Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// The real import takes the season names from the Library.
func TestImportReadsSeasonNamesFromTheLibrary(t *testing.T) {
	w := showSetup(t, []int{2}, "[Grp] Copper Valley Rising - E02v2 - Flood (1080p WEB-DL).mkv")
	seasonNamedRising(t, w)
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t, 2); sl.FileID == nil {
		t.Fatalf("S01E02 is %s with no file", sl.State)
	}
}

// Import by hand suggests the episode of a file that names its season.
func TestScanByHandReadsSeasonNames(t *testing.T) {
	for _, alias := range []string{"[]", `["Copper Valley Rising"]`} {
		w := showSetup(t, nil, "[Grp] Copper Valley Rising - E02 - Flood (1080p WEB-DL).mkv", "[Grp] Copper Valley Rising - E03v2 (1080p WEB-DL).mkv",
			"[Movie] Copper Valley Rising (2019) 1080p BluRay.mkv")
		seasonNamedRising(t, w)
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET aliases = ?", alias)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		sc, err := (&Importer{Store: w.s}).ScanByHand(context.Background(), filepath.Join(w.dl, packName))
		if err != nil || len(sc.Files) != 3 {
			t.Fatalf("%+v %v", sc, err)
		}
		if g := sc.Files[2].Guess; g.SlotID != 0 {
			t.Errorf("a movie was taken for an episode: %+v", g)
		}
		for i, f := range sc.Files[:2] {
			if f.Guess.SlotID != w.slots[i+2] {
				t.Errorf("aliases %s, %s: guessed %+v, want slot %d", alias, f.Name, f.Guess, w.slots[i+2])
			}
		}
	}
}

// While a pack still downloads, the files to come say how it counts.
func TestPlanEpisodesNumberingCountsFilesToCome(t *testing.T) {
	name := func(n int) Candidate {
		return Candidate{Path: fmt.Sprintf("/dl/x/[G] Some Show Rising - %d [1080p].mkv", n), Size: 1}
	}
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Some Show", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Some Show", SeasonNames: map[int]string{2: "Rising"}}}
	for n := 1; n <= 36; n++ {
		ref := mediafiles.EpisodeRef{ItemID: int64(n), Season: 1, Episode: n, Absolute: n}
		if n > 12 {
			ref.Season, ref.Episode = 2, n-12
			tgt.seen = append(tgt.seen, name(n))
		}
		tgt.Episodes = append(tgt.Episodes, Episode{Ref: ref, SlotID: int64(n), Wanted: n > 24})
	}
	for _, s := range PlanEpisodes([]Candidate{name(13), name(24)}, tgt) {
		if s.Method == "hardlink" {
			t.Errorf("%s placed on %v", s.SourceFile, s.TargetSlotIDs)
		}
	}
}

// A file whose own name gives the show and a bare number is guessed as before.
func TestScanByHandPlainRunningNumber(t *testing.T) {
	w := showSetup(t, nil, "Copper Valley - 03 [1080p].mkv")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET numbers = json_set(numbers, '$.absolute', json_extract(numbers, '$.episode')) WHERE kind = 'episode'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	seasonNamedRising(t, w)
	sc, err := (&Importer{Store: w.s}).ScanByHand(context.Background(), filepath.Join(w.dl, packName))
	if err != nil || len(sc.Files) != 1 || sc.Files[0].Guess.SlotID != w.slots[3] {
		t.Fatalf("%+v %v", sc.Files, err)
	}
}

// Episodes this download placed earlier still say how it counts.
func TestPlanEpisodesNumberingCountsPlacedEpisodes(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Some Show", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Some Show", SeasonNames: map[int]string{2: "Rising"}}}
	for n := 1; n <= 36; n++ {
		ref := mediafiles.EpisodeRef{ItemID: int64(n), Season: 1, Episode: n, Absolute: n}
		if n > 12 {
			ref.Season, ref.Episode = 2, n-12
		}
		if n > 12 && n <= 24 {
			tgt.seen = append(tgt.seen, Candidate{Path: fmt.Sprintf("x/[G] Some Show Rising - %d [1080p].mkv", n), Size: 1})
		}
		tgt.Episodes = append(tgt.Episodes, Episode{Ref: ref, SlotID: int64(n), Wanted: n > 13, asked: n > 12})
	}
	if s := PlanEpisodes([]Candidate{{Path: "/dl/x/[G] Some Show Rising - 14 [1080p].mkv", Size: 1}}, tgt)[0]; s.Method == "hardlink" {
		t.Fatalf("placed on %v, which may be another episode", s.TargetSlotIDs)
	}
}

// The file may leave out the season's name that its release gives: it is still
// the episode the release was grabbed for.
func TestPlanEpisodesFileWithoutTheSeasonName(t *testing.T) {
	release := "[Knight-Subs] Bleach Thousand-Year Blood War - 42 (1080p)"
	for _, file := range []string{"[Knight-Subs] Bleach - 42 (1080p)", "[Knight-Subs] Thousand-Year Blood War - 42 (1080p)"} {
		s := PlanEpisodes([]Candidate{{Path: "/dl/x/" + file + ".mkv", Size: 1}}, bleach(release, 1742))[0]
		if s.Method != "hardlink" || !slices.Equal(s.TargetSlotIDs, []int64{1742}) {
			t.Errorf("%q: %s %v %v", file, s.Method, s.TargetSlotIDs, s.Why)
		}
	}
}

// In a folder named after the show, a number the named season does not have is still
// suggested as the running number it is.
func TestScanByHandRunningNumberInTheShowFolder(t *testing.T) {
	w := showSetup(t, nil, "[Grp] Copper Valley Rising - 14 [1080p].mkv")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET numbers = json_set(numbers, '$.absolute', json_extract(numbers, '$.episode') + 10) WHERE kind = 'episode'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	seasonNamedRising(t, w)
	sc, err := (&Importer{Store: w.s}).ScanByHand(context.Background(), filepath.Join(w.dl, packName))
	if err != nil || len(sc.Files) != 1 || sc.Files[0].Guess.SlotID != w.slots[4] {
		t.Fatalf("%+v %v", sc.Files, err)
	}
}

// A file named after another season than its number says is left to the user.
func TestScanByHandNameAndNumberDisagree(t *testing.T) {
	w := showSetup(t, nil, "mixed/Copper Valley Rising S01E02 1080p WEB-GRP.mkv", "mixed/Copper Valley.The Final Season.01.1080p.WEB-GRP.mkv")
	seasonNamed(t, w, 2, "Rising")
	seasonNamed(t, w, 3, "The Final Season")
	sc, err := (&Importer{Store: w.s}).ScanByHand(context.Background(), filepath.Join(w.dl, packName))
	if err != nil || len(sc.Files) != 2 {
		t.Fatalf("%+v %v", sc, err)
	}
	for _, f := range sc.Files {
		if f.Guess.SlotID != 0 {
			t.Errorf("%s: guessed %+v", f.Name, f.Guess)
		}
	}
}
