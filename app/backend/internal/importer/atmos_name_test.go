package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestMoviePlanNamesAtmos(t *testing.T) {
	path := filepath.Join(t.TempDir(), relName+".mp4")
	tracks := append(audioMP4Track("vide", "hvc1", "und"), audioMP4Track("soun", "ec-3", "eng")...)
	data := append(audioMP4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), audioMP4Box("moov", tracks)...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	target := target(t.TempDir())
	ns := mediafiles.NamingDefaults()
	ns.RenameOnImport = true
	ns.FilePattern = "{title} [{audio}]"
	target.Naming = &ns
	target.ReleaseName = "Dune.Part.Two.2024.2160p.WEB-DL.DDPA5.1-GROUP"
	steps := Plan([]Candidate{{Path: path, Size: int64(len(data))}}, target)
	if len(steps) != 1 || steps[0].Method != "hardlink" || !strings.HasSuffix(steps[0].TargetPath, "[EAC3 Atmos].mp4") {
		t.Fatalf("plan: %+v", steps)
	}
}
