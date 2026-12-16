package importer

import (
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1977: a grabbed anime-group file with no year is placed on the movie it
// was grabbed for; another movie's file is not.
func TestPlanGrabbedAnimeGroupFile(t *testing.T) {
	tg := target(t.TempDir())
	rel := "[Headset] PATLABOR EZY File 2 [BD 1080p HEVC Opus].mkv"
	tg.TitleName, tg.Aliases, tg.Year, tg.ReleaseName = "Patlabor EZY File 2", nil, 2026, rel
	if s := Plan([]Candidate{{Path: filepath.Join("/dl", rel), Size: 1000}}, tg)[0]; s.Method != "hardlink" || s.Confidence < 0.7 {
		t.Fatalf("grabbed file not placed: %s %v", s.Method, s.Why)
	}
	other := "[Headset] PATLABOR EZY File 3 [BD 1080p HEVC Opus].mkv"
	if s := Plan([]Candidate{{Path: filepath.Join("/dl", other), Size: 1000}}, tg)[0]; s.Method == "hardlink" {
		t.Fatalf("another movie's file was placed: %v", s.Why)
	}
}

// Another library movie of the same name keeps the file for a person.
func TestPlanGrabbedNoYearFileSharedName(t *testing.T) {
	tg := target(t.TempDir())
	rel := "[Headset] PATLABOR EZY File 2 [BD 1080p HEVC Opus].mkv"
	tg.TitleName, tg.Aliases, tg.Year, tg.ReleaseName = "Patlabor EZY File 2", nil, 2026, rel
	tg.Others = []mediafiles.TitleRef{{ID: 99, Name: "Patlabor EZY File 2", Year: 1990}}
	if s := Plan([]Candidate{{Path: filepath.Join("/dl", rel), Size: 1000}}, tg)[0]; s.Method == "hardlink" {
		t.Fatalf("placed though another movie has the name: %v", s.Why)
	}
}
