package arrapi

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3290: apps that ask as they ask Radarr don't get the rest of an ID tag as
// the release group.
func TestMovieFileGroupWithoutIDTag(t *testing.T) {
	bad, name := "78}", "M (2010) [Bluray-1080p]-GRP {tmdb-78}"
	f := mediafiles.File{RelativePath: "M (2010)/" + name + ".mkv", Group: &bad, ReleaseName: &name}
	if mf := mediaFileOf("radarr", f, "/movies", "M (2010)"); mf.ReleaseGroup != "GRP" {
		t.Errorf("group %q", mf.ReleaseGroup)
	}
}
