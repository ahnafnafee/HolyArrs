package shows

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func writeAll(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, r := range rels {
		p := filepath.Join(root, filepath.FromSlash(r))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(r), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	s2        = "Lab Show (2025)/Season 2/"
	multiBase = s2 + "Lab.Show.S02E01E02.720p.HDTV.x264-GRP"
)

// What a media server writes for a season and its episodes.
var season2Files = []string{
	multiBase + ".nfo",
	multiBase + "-thumb.jpg",
	multiBase + ".trickplay/320 - 10x10,3200/0.jpg",
	s2 + "Lab.Show.S02E01.old-name-thumb.png",
	s2 + "season.nfo",
	s2 + "folder.jpg",
	s2 + "banner.png",
	s2 + "backdrop2.jpg",
	"Lab Show (2025)/season02-poster.jpg",
}

// #2063: deleting a season takes the artwork and metadata of it to the
// holding folder too, so the emptied season folder goes; Recently deleted
// brings them back.
func TestDeleteSeasonTakesArtworkAndMetadata(t *testing.T) {
	svc, _, lf, id := showDeleteWorld(t)
	ctx := context.Background()
	if err := os.RemoveAll(filepath.Join(lf.Path, filepath.FromSlash(s2+"Sample"))); err != nil {
		t.Fatal(err)
	}
	stay := []string{"Lab Show (2025)/tvshow.nfo", "Lab Show (2025)/poster.jpg", "Lab Show (2025)/season01-poster.jpg", "Lab Show (2025)/Season 1/folder.jpg"}
	writeAll(t, lf.Path, append(append([]string{}, season2Files...), stay...)...)
	two := 2
	p, err := svc.RemoveEpisodes(ctx, id, library.RemoveScope{Season: &two}, library.RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range season2Files {
		if onDisk(lf, f) {
			t.Errorf("stayed: %s", f)
		}
	}
	if onDisk(lf, "Lab Show (2025)/Season 2") {
		t.Error("the season folder stayed")
	}
	for _, f := range stay {
		if !onDisk(lf, f) {
			t.Errorf("went: %s", f)
		}
	}
	res, _, err := svc.RestoreHeld(ctx, []int64{p.Held[0].FileID}, "", domain.System)
	if err != nil || res[0].Result != "restored" {
		t.Fatalf("%+v %v", res, err)
	}
	for _, f := range season2Files {
		if !onDisk(lf, f) {
			t.Errorf("not restored: %s", f)
		}
	}
}

// A file of a person's own stays, and so does the folder holding it; with a
// video left in the season folder its artwork stays too.
func TestDeleteSeasonLeavesOwnFiles(t *testing.T) {
	for _, extra := range []string{s2 + "my-notes.txt", s2 + "holiday.mkv"} {
		svc, _, lf, id := showDeleteWorld(t)
		if err := os.RemoveAll(filepath.Join(lf.Path, filepath.FromSlash(s2+"Sample"))); err != nil {
			t.Fatal(err)
		}
		writeAll(t, lf.Path, extra, s2+"folder.jpg", s2+"family photo.jpg", "Lab Show (2025)/season02-poster.jpg")
		two := 2
		if _, err := svc.RemoveEpisodes(context.Background(), id, library.RemoveScope{Season: &two}, library.RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
			t.Fatal(err)
		}
		video := filepath.Ext(extra) == ".mkv"
		if !onDisk(lf, extra) || !onDisk(lf, s2+"family photo.jpg") || onDisk(lf, s2+"folder.jpg") != video || onDisk(lf, "Lab Show (2025)/season02-poster.jpg") != video {
			t.Errorf("%s: folder.jpg stayed = %v", extra, onDisk(lf, s2+"folder.jpg"))
		}
	}
}

// Deleting single episodes takes only their own files, not the season's.
func TestDeleteEpisodeTakesItsSidecarsOnly(t *testing.T) {
	svc, s, lf, id := showDeleteWorld(t)
	one := "Lab Show (2025)/Season 1/Lab.Show.S01E01.1080p.WEB-DL.H264-GRP"
	writeAll(t, lf.Path, one+"-thumb.jpg", one+".trickplay/320/0.jpg", "Lab Show (2025)/Season 1/folder.jpg")
	eps := episodes(t, s, id)
	if _, err := svc.RemoveEpisodes(context.Background(), id, library.RemoveScope{EpisodeIDs: []int64{eps["S01E01"].ItemID}}, library.RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if onDisk(lf, one+"-thumb.jpg") || onDisk(lf, one+".trickplay") || !onDisk(lf, "Lab Show (2025)/Season 1/folder.jpg") {
		t.Error("sidecars")
	}
}

// Deleting the whole show takes every season's art and the show's own, so
// the show folder goes; an Emby metadata folder goes with its episode.
func TestDeleteShowTakesAllArtwork(t *testing.T) {
	svc, _, lf, id := showDeleteWorld(t)
	ctx := context.Background()
	// Only adopted files: the found ones would keep their folders.
	if err := os.RemoveAll(filepath.Join(lf.Path, filepath.FromSlash(s2+"Sample"))); err != nil {
		t.Fatal(err)
	}
	show := "Lab Show (2025)/"
	art := []string{show + "tvshow.nfo", show + "poster.jpg", show + "season-all-poster.jpg", show + "season01-poster.jpg",
		show + ".actors/Some_One.jpg", s2 + "folder.jpg", s2 + "metadata/Lab.Show.S02E01E02.720p.HDTV.x264-GRP.jpg"}
	writeAll(t, lf.Path, art...)
	p, err := svc.Remove(ctx, id, library.RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil || len(p.Held) != 3 {
		t.Fatalf("%v %+v", err, p)
	}
	// Season 1 keeps found videos: its own art and the show's stay.
	for _, f := range art {
		want := f == s2+"folder.jpg" || f == s2+"metadata/Lab.Show.S02E01E02.720p.HDTV.x264-GRP.jpg"
		if onDisk(lf, f) == want {
			t.Errorf("%s on disk = %v", f, onDisk(lf, f))
		}
	}
	if onDisk(lf, s2+"metadata") {
		t.Error("the emptied metadata folder stayed")
	}
}
