package importer

import (
	"path"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1069: a season pack whose files are named loosely gets the torrent's
// name with the episode added; a one-video movie grab keeps the torrent's
// name; a file not from a grab falls back to its own name.
func TestReleaseTorrentImport1069(t *testing.T) {
	ns := mediafiles.NamingDefaults()
	ns.RenameOnImport = true
	ns.EpisodePattern = "{release_torrent}"
	ns.FilePattern = "{release_torrent}"
	torrent := "Show.S01.MULTI.1080p.WEB.H264-TEAM"
	src := "/dl/" + torrent + "/show ep3.mkv"
	eps := []Episode{{Ref: mediafiles.EpisodeRef{Season: 1, Episode: 3}, Name: "Three"}}
	tgt := ShowTarget{FolderName: "Show (2024)", Show: mediafiles.TitleRef{Name: "Show", Year: 2024}, Order: mediafiles.OrderAired, Naming: &ns, ReleaseName: torrent}
	got := tgt.episodePath(releasename.Parse("show ep3", releasename.Hints{Show: true}), src, eps)
	if path.Base(got) != "Show.S01E03.MULTI.1080p.WEB.H264-TEAM.mkv" {
		t.Fatalf("pack = %s", got)
	}
	tgt.ReleaseName = ""
	if got := tgt.episodePath(releasename.Parse("show ep3", releasename.Hints{Show: true}), src, eps); path.Base(got) != "show ep3.mkv" {
		t.Fatalf("no grab = %s", got)
	}
	mt := Target{TitleName: "Movie", Year: 2024, Naming: &ns, ReleaseName: "Movie.2024.MULTi.1080p.BluRay-TEAM", oneVideo: true}
	if got := mt.fileName(releasename.Parse("m", releasename.Hints{}), "/dl/x/m.mkv"); got != "Movie.2024.MULTi.1080p.BluRay-TEAM.mkv" {
		t.Fatalf("movie = %s", got)
	}
}
