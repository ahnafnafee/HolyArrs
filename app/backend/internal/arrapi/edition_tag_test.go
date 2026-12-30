package arrapi

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3007: apps that ask as they ask Radarr get the edition of a file's tag.
func TestMovieFileEditionReadsTheTag(t *testing.T) {
	f := mediafiles.File{RelativePath: "M (2010)/M (2010) {edition-Workprint}.mkv", MediaInfo: map[string]any{"edition": "", "edition_source": "unknown"}}
	if mf := mediaFileOf("radarr", f, "/movies", "M (2010)"); mf.Edition == nil || *mf.Edition != "Workprint" {
		t.Errorf("edition %v", mf.Edition)
	}
}
