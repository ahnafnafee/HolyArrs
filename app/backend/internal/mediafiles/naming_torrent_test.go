package mediafiles

import "testing"

// {release_torrent} names a file by the download's name, and adds the
// episode to a season pack's name.
func TestReleaseTorrentWord1069(t *testing.T) {
	s := NamingDefaults()
	s.FilePattern = "{release_torrent}"
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := FileName(s, NameFacts{Title: "Dune", Release: "abc123", Torrent: "Dune.2021.MULTi.1080p.BluRay-TEAM", Ext: ".mkv"}); got != "Dune.2021.MULTi.1080p.BluRay-TEAM.mkv" {
		t.Fatalf("movie = %q", got)
	}
	f := NamingDefaults()
	f.FolderPattern = "{release_torrent}"
	if f.Validate() == nil {
		t.Fatal("a folder pattern without the title must not save")
	}
	// Not a download of its own: the release name stands in.
	if got := FileName(s, NameFacts{Title: "Dune", Release: "Dune.2021.1080p-GRP", Ext: ".mkv"}); got != "Dune.2021.1080p-GRP.mkv" {
		t.Fatalf("no torrent = %q", got)
	}
}

func TestReleaseTorrentEpisode1069(t *testing.T) {
	s := NamingDefaults()
	s.EpisodePattern = "{release_torrent}"
	if err := s.Validate(); err != nil {
		t.Fatalf("a torrent name alone must save: %v", err)
	}
	for _, c := range []struct {
		name, torrent string
		season        int
		eps           []int
		want          string
	}{
		{"pack", "Show.S01.MULTI.1080p-TEAM", 1, []int{3}, "Show.S01E03.MULTI.1080p-TEAM.mkv"},
		{"pack spaces", "Show S02 1080p WEB-TEAM", 2, []int{10}, "Show S02E10 1080p WEB-TEAM.mkv"},
		{"two episodes", "Show.S01.1080p-TEAM", 1, []int{3, 4}, "Show.S01E03-E04.1080p-TEAM.mkv"},
		{"lower case", "show.s01.1080p-team", 1, []int{3}, "show.S01E03.1080p-team.mkv"},
		{"one-episode torrent", "Show.S01E03.1080p-TEAM", 1, []int{3}, "Show.S01E03.1080p-TEAM.mkv"},
		{"season range", "Show.S01-S03.1080p-TEAM", 1, []int{3}, "Show.S01-S03.1080p-TEAM.mkv"},
		{"other season", "Show.S02.1080p-TEAM", 1, []int{3}, "Show.S02.1080p-TEAM.mkv"},
		{"no season code", "Show.Season.1.1080p-TEAM", 1, []int{3}, "Show.Season.1.1080p-TEAM.mkv"},
	} {
		got := EpisodeFile(s, EpisodeFacts{NameFacts: NameFacts{Title: "Show", Torrent: c.torrent, Ext: ".mkv"}, Season: c.season, Episodes: c.eps})
		if got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
