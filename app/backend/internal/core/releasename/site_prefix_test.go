package releasename

import (
	"slices"
	"testing"
)

// A site's name in front of a Release name is dropped: the name reads the
// same as without it, and carries the site_prefix flag.
func TestParseSitePrefix(t *testing.T) {
	const quai = "38.5.Quai.des.Orfevres.2023.FRENCH.1080p.WEB.H264-FW.mkv"
	const keepers = "The.Lantern.Keepers.2021.1080p.WEB-DL-QUILL"
	cases := []struct{ name, bare string }{
		{"[ Torrent911.io ] " + quai, quai},
		{"[Torrent911.io] " + quai, quai},
		{"[ www.Torrent911.io ] " + quai, quai},
		{"( Torrent911.io ) " + quai, quai},
		{"(www.torrent911.io) " + quai, quai},
		{"[ www.site.co.uk ] - " + keepers, keepers},
		{"www.site.org - " + keepers, keepers},
		{"[www.site.org] - " + keepers, keepers},
		{"[ Torrent911.io ] Show.S01E01.1080p.WEB.H264-GRP.mkv", "Show.S01E01.1080p.WEB.H264-GRP.mkv"},
	}
	for _, c := range cases {
		got, want := Parse(c.name, Hints{}), Parse(c.bare, Hints{})
		if !got.Has("site_prefix") || got.Title != want.Title || got.Year != want.Year || got.Group != want.Group ||
			got.Source != want.Source || got.Kind != want.Kind || !slices.Equal(got.Languages, want.Languages) {
			t.Errorf("%s:\n got title %q year %d group %q source %q kind %q langs %v flags %v\nwant title %q year %d group %q source %q kind %q langs %v",
				c.name, got.Title.Value, got.Year.Value, got.Group.Value, got.Source.Value, got.Kind.Value, got.Languages, got.Flags,
				want.Title.Value, want.Year.Value, want.Group.Value, want.Source.Value, want.Kind.Value, want.Languages)
		}
	}
	if r := Parse("[ Torrent911.io ] "+quai, Hints{}); r.Title.Value != "38 5 Quai des Orfevres" || r.Year.Value != 2023 || r.Group.Value != "FW" {
		t.Errorf("site prefix: got title %q year %d group %q", r.Title.Value, r.Year.Value, r.Group.Value)
	}
}

// Names that only look like a site in front keep their title and group:
// an anime [Group] has no domain, a dotted title needs a bracket or "www."
// to be read as a site.
func TestParseNoSitePrefix(t *testing.T) {
	cases := []struct{ name, title, group string }{
		{"38.5.Quai.des.Orfevres.2023.FRENCH.1080p.WEB.H264-FW.mkv", "38 5 Quai des Orfevres", "FW"},
		{"[SubsPlease] Show - 01 [1080p].mkv", "Show", "SubsPlease"},
		{"[Naruto-Kun.Hu] Naruto - 061 [1080p].mkv", "Naruto", "Naruto-Kun.Hu"},
		{"Mr.Robot - S01E01.mkv", "Mr Robot", ""},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{})
		if r.Has("site_prefix") || r.Title.Value != c.title || r.Group.Value != c.group {
			t.Errorf("%s:\n got title %q group %q flags %v\nwant title %q group %q, no site_prefix", c.name, r.Title.Value, r.Group.Value, r.Flags, c.title, c.group)
		}
	}
}

// Album names use the same rule: a site in front is dropped, a dotted
// artist before " - " stays.
func TestParseMusicSitePrefix(t *testing.T) {
	cases := []struct {
		name, artist, album string
		year                int
		prefix              bool
	}{
		{"Dr.Dre - 2001 (1999) [FLAC]", "Dr.Dre", "2001", 1999, false},
		{"[ Torrent911.io ] Dr.Dre - 2001 (1999) [FLAC]", "Dr.Dre", "2001", 1999, true},
		{"www.site.org - Artist Name - Album Title (2020) [FLAC 24bit]", "Artist Name", "Album Title", 2020, true},
		{"[ Torrent911.io ] Artist Name - Album Title (2020) [FLAC 24bit]", "Artist Name", "Album Title", 2020, true},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Music: true})
		if r.Has("site_prefix") != c.prefix || r.Music.Artist != c.artist || r.Music.Album != c.album || r.Year.Value != c.year {
			t.Errorf("%s:\n got artist %q album %q year %d flags %v\nwant artist %q album %q year %d site_prefix %v",
				c.name, r.Music.Artist, r.Music.Album, r.Year.Value, r.Flags, c.artist, c.album, c.year, c.prefix)
		}
	}
}
