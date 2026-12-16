package mediafiles

import "testing"

// #1558: a site's tag in front of a release name never reaches a file name.
func TestReleaseWordsDropSiteTag(t *testing.T) {
	cases := []struct{ pat, release, torrent, want string }{
		{"{release}", "[www.UIndex.org] - Heat.1995.1080p.BluRay.x264-GRP", "", "Heat.1995.1080p.BluRay.x264-GRP"},
		{"{release_torrent}", "heat", "[www.UIndex.org] - Heat.1995.1080p.BluRay.x264-GRP", "Heat.1995.1080p.BluRay.x264-GRP"},
		{"{release}", "www.UIndex.org - Heat.1995.1080p.BluRay.x264-GRP", "", "Heat.1995.1080p.BluRay.x264-GRP"},
		{"{release}", "[ Torrent911.io ] Heat.1995.FRENCH.1080p.WEB-GRP", "", "Heat.1995.FRENCH.1080p.WEB-GRP"},
		{"{release}", "(site.org) Heat.1995.1080p.WEB-GRP", "", "Heat.1995.1080p.WEB-GRP"},
		// Not site tags: these stay whole.
		{"{release}", "Heat.1995.1080p.BluRay.x264-GRP", "", "Heat.1995.1080p.BluRay.x264-GRP"},
		{"{release}", "Mr.Robot - S01E01 - eps1.0", "", "Mr.Robot - S01E01 - eps1.0"},
		{"{release}", "[SubsPlease] Frieren - 01 (1080p)", "", "[SubsPlease] Frieren - 01 (1080p)"},
		{"{release}", "[Naruto-Kun.Hu] Naruto - 001", "", "[Naruto-Kun.Hu] Naruto - 001"},
		{"{release}", "", "", ""},
	}
	for _, c := range cases {
		s := NamingDefaults()
		s.FilePattern = c.pat
		f := NameFacts{Title: "Heat", Year: 1995, Release: c.release, Torrent: c.torrent}
		if got := render(s, c.pat, f); got != CleanWith(s, c.want) {
			t.Errorf("%s with %q/%q = %q, want %q", c.pat, c.release, c.torrent, got, CleanWith(s, c.want))
		}
	}
}

// A season pack with a site tag gets the episode and loses the tag.
func TestPackTorrentDropsSiteTag(t *testing.T) {
	got := packEpisode(siteless("[www.UIndex.org] - Copper.Valley.S01.1080p.WEB-GRP"), 1, "S01E02")
	if got != "Copper.Valley.S01E02.1080p.WEB-GRP" {
		t.Fatalf("got %q", got)
	}
}
