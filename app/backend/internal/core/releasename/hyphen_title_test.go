package releasename

import "testing"

// #3297: a hyphen in a title is not the one before the group, which comes
// after a year, a quality or episode numbers.
func TestParseHyphenTitle(t *testing.T) {
	for name, c := range map[string]struct {
		title, group string
		year, res    int
	}{
		"Spider-Man.mkv":                          {"Spider-Man", "", 0, 0},
		"X-Men":                                   {"X-Men", "", 0, 0},
		"WALL-E.mkv":                              {"WALL-E", "", 0, 0},
		"Catch-22.mkv":                            {"Catch-22", "", 0, 0},
		"Spider-Man 1080p BluRay.mkv":             {"Spider-Man", "", 0, 1080},
		"Spider-Man.1080p.BluRay.x264.mkv":        {"Spider-Man", "", 0, 1080},
		"Spider-Man {tmdb-557}.mkv":               {"Spider-Man", "", 0, 0},
		"Spider-Man {edition-Extended} 1080p.mkv": {"Spider-Man", "", 0, 1080},
		"The.Amazing.Spider-Man.mkv":              {"The Amazing Spider-Man", "", 0, 0},
		"Spider-Man (2002) 1080p BluRay-GRP.mkv":  {"Spider-Man", "GRP", 2002, 1080},
		"Spider-Man.1080p.BluRay.x264-GRP":        {"Spider-Man", "GRP", 0, 1080},
		"X-Men.2000.1080p.BluRay.x264-GRP":        {"X-Men", "GRP", 2000, 1080},
		"Some.Movie.DVDRip-GRP":                   {"Some Movie", "GRP", 0, 480},
		"Some.Movie.German.DL.1080p.WEB.h264-GRP": {"Some Movie", "GRP", 0, 1080},
		"Movie Title 1080p-GRP":                   {"Movie Title", "GRP", 0, 1080},
	} {
		p := Parse(name, Hints{})
		if p.Title.Value != c.title || p.Group.Value != c.group || p.Year.Value != c.year || p.Resolution.Value != c.res {
			t.Errorf("%q: title %q group %q year %d res %d", name, p.Title.Value, p.Group.Value, p.Year.Value, p.Resolution.Value)
		}
	}
	// Everything that looks like a release before the hyphen keeps the group.
	for _, n := range []string{"Show.S01E02.1080p.WEB.h264-GRP", "Show.S01E02-GRP", "Show.S01-GRP", "Show 1x02-GRP", "Show.2024.05.06-GRP", "Spider-Man.2002-GRP",
		"Movie_Title_1080p-GRP", "Movie.Title.x264-GRP", "Heat Bluray-1080p-GRP", "Heat [WEBDL-1080p]-GRP", "Heat {tmdb-949} [Bluray-1080p]-GRP", "Movie.Title.DVDRip-XviD-GRP",
		"Movie.Title.HDTV-x264-GRP", "Movie.Title.WEB-DL-1080p-GRP", "Naruto - 123-GRP", "One Piece - 1085v2-GRP", "One.Piece.1071-GRP", "Heat.{tmdb-949}-GRP", "Movie.Title.H.264-GRP",
		"Movie.Title.UNCUT-GRP", "Movie.Title.LiMiTED-GRP", "Movie.Title.NORDiC-GRP", "Movie.Title.SUBBED-GRP", "Movie.Title.VOSTFR-GRP", "Film.DUTCH-GRP", "Film.Hindi-GRP",
		"the-matrix-1999-1080p-bluray-x264-GRP", "Movie+Title+2002+1080p-GRP"} {
		if p := Parse(n, Hints{}); p.Group.Value != "GRP" || IsTitleEnd(n, "GRP") {
			t.Errorf("%q: group %q", n, p.Group.Value)
		}
	}
	for n, abs := range map[string]string{"Naruto - 123-GRP.mkv": "Naruto", "One Piece - 1085v2-GRP.mkv": "One Piece"} {
		if p := Parse(n, Hints{Show: true}); p.Show == nil || p.Title.Value != abs || p.Group.Value != "GRP" {
			t.Errorf("%q: %q %q %+v", n, p.Title.Value, p.Group.Value, p.Show)
		}
	}
	for n, title := range map[string]string{"Spider-Man-2002.mkv": "Spider-Man", "Movie Title-cd1.avi": "Movie Title", "Movie Title-part1.mkv": "Movie Title"} {
		if p := Parse(n, Hints{}); p.Title.Value != title {
			t.Errorf("%q: title %q", n, p.Title.Value)
		}
	}
	if IsTitleEnd("Spider-Man.1080p.BluRay-Ma", "Ma") || !IsTitleEnd("Spider-Man.1080p", "Man") {
		t.Error("the start of a title's last part is not its end")
	}
}
