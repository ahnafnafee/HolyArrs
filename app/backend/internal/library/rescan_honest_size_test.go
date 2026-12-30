package library

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An honest 1440p file remuxed in place keeps the release it came from; one
// replaced by a 720p file does not.
func TestStaleReleaseOfA1440pFile(t *testing.T) {
	const rel = "Dune.2024.1440p.WEB-DL.H264-GRP"
	for header, want := range map[string]string{"1080p": rel, "720p": "Dune (2024)"} {
		name := rel
		f := mediafiles.File{RelativePath: "Dune (2024)/Dune (2024).mkv", ReleaseName: &name}
		dropStaleRelease(&f, map[string]any{"resolution": header})
		if *f.ReleaseName != want {
			t.Errorf("%s: %q, want %q", header, *f.ReleaseName, want)
		}
	}
}
