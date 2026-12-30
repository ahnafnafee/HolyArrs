package importer

import (
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3046: a grabbed movie whose release writes ø as oe and å as aa imports,
// and a file naming another movie still does not.
func TestPlanNordicNameWrittenOut(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		title, rel string
		want       bool
	}{
		{"Trollet på Blåbærøya", "Trollet.Paa.Blaabaeroeya.2020.NORWEGiAN.1080p.WEB-DL.H.264-GROUP", true},
		{"Trollet på Blåbærøya", "Trollet.Pa.Blabaeroya.2020.NORWEGiAN.1080p.WEB-DL.H.264-GROUP", true},
		{"Ångström", "Aangstroem.2020.1080p.WEB-DL.H.264-GROUP", true},
		{"Trollet på Blåbærøya", "Trollet.Paa.Fjellet.2020.NORWEGiAN.1080p.WEB-DL.H.264-GROUP", false},
	} {
		tg := Target{LibraryPath: t.TempDir(), FolderName: FolderName(c.title, 2020), TitleID: 1, TitleName: c.title, Year: 2020, SlotIDs: []int64{7}, ReleaseName: c.rel}
		s := Plan([]Candidate{{Path: filepath.Join(dir, c.rel+".mkv"), Size: 1000}}, tg)[0]
		if got := s.Method == "hardlink"; got != c.want {
			t.Errorf("%s for %q: %s %v", c.rel, c.title, s.Method, s.Why)
		}
	}
}

// A file named "Boe" with no year imports for the grabbed "Boe" although "Bø"
// is in the Library too, and never for "Bø" while there is a "Boe".
func TestPlanWrittenOutNameBesideAnother(t *testing.T) {
	const boe = "Boe.1080p.WEB-DL.H.264-GROUP"
	for _, c := range []struct {
		title, other, grab, file string
		want                     bool
	}{
		{"Boe", "Bø", boe, boe, true},
		{"Boe", "Bø", "Boe.2001.1080p.WEB-DL.H.264-GROUP", boe, true},
		{"Boe", "Boe", boe, boe, false},
		{"Bø", "Boe", boe, boe, false},
		{"Dune", "Dune Returns", "Dune [1080p] Returns", "Dune [1080p] Returns", false},
	} {
		tg := Target{LibraryPath: t.TempDir(), FolderName: FolderName(c.title, 2001), TitleID: 1, TitleName: c.title, Year: 2001, SlotIDs: []int64{7}, ReleaseName: c.grab,
			Others: []mediafiles.TitleRef{{ID: 2, Name: c.other, Year: 2015}}}
		s := Plan([]Candidate{{Path: filepath.Join(t.TempDir(), c.file+".mkv"), Size: 1000}}, tg)[0]
		if got := s.Method == "hardlink"; got != c.want {
			t.Errorf("%q beside %q, grab %s: %s %v", c.title, c.other, c.grab, s.Method, s.Why)
		}
	}
}
