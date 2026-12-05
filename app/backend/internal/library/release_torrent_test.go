package library

import (
	"path"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1069: a rename reads the saved torrent name, and the settings screen's
// example shows the word on a season pack.
func TestReleaseTorrentRenameAndExample1069(t *testing.T) {
	var fa mediafiles.NameFacts
	addMediaLabels(mediafiles.File{MediaInfo: map[string]any{"torrent_name": "Show.S01.1080p-TEAM"}}, &fa)
	if fa.Torrent != "Show.S01.1080p-TEAM" {
		t.Fatalf("rename facts = %q", fa.Torrent)
	}
	ns := mediafiles.NamingDefaults()
	ns.EpisodePattern = "{release_torrent}"
	if got := path.Base(episodeExamples(ns)["episode"]); got != "Copper.Valley.S01E02.MULTi.1080p.WEB.EAC3.5.1.h264-HOLYARRS.mkv" {
		t.Fatalf("example = %q", got)
	}
}
