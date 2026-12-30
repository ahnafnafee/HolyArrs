package arrapi

import (
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The old apps know no 1440p: such a file is sent as the quality it is judged by.
func TestSizesBetweenTheClassesAsTheOldAppsKnowThem(t *testing.T) {
	for res, want := range map[int][2]string{1440: {"WEBDL-1080p", "1920x1080"}, 4320: {"WEBDL-2160p", "3840x2160"}, 540: {"WEBDL-480p", "640x480"}, 1080: {"WEBDL-1080p", "1920x1080"}} {
		for _, side := range []string{"radarr", "sonarr"} {
			mf := mediaFileOf(side, mediafiles.File{Quality: mediafiles.Quality{Source: "web_dl", Resolution: res}}, "/m", "F")
			q := mf.Quality["quality"].(wireQuality)
			if q.Name != want[0] || q.ID == 0 || mf.MediaInfo["resolution"] != want[1] {
				t.Errorf("%s %d: %+v %v, want %v", side, res, q, mf.MediaInfo["resolution"], want)
			}
			// The grab, queue and history name the Release the same way.
			if r := qualityOfRelease(side, "Dune.2024."+strconv.Itoa(res)+"p.WEB-DL.H264-GRP")["quality"]; r != q {
				t.Errorf("%s %d: Release %+v, file %+v", side, res, r, q)
			}
		}
	}
}
