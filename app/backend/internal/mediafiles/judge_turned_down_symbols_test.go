package mediafiles

import "testing"

// Names that differ only in a symbol that changes the release are different
// releases: a turned down HDR10+ or DD+ file must not refuse the HDR10 or DD
// one of the same group, and a name ending in TS is a telesync, not a file
// with a .ts extension.
func TestTurnedDownKeepsMeaningfulSymbols(t *testing.T) {
	for _, c := range []struct{ blocked, other string }{
		{"Movie.2021.2160p.WEB-DL.DDP5.1.HDR10+.H265-GRP", "Movie.2021.2160p.WEB-DL.DDP5.1.HDR10.H265-GRP"},
		{"Show.S01E01.1080p.AMZN.WEB-DL.DD+5.1.H.264-GRP", "Show.S01E01.1080p.AMZN.WEB-DL.DD5.1.H.264-GRP"},
		{"Show.S01E01.1080p.WEB-DL.x264-GRP", "Show.S01E01.1080p.WEB-DL.x264-GRP.PROPER"},
		{"Show.S01E01.1080p.WEB-DL.x264-GRP", "Show.S01E01.REPACK.1080p.WEB-DL.x264-GRP"},
		{"Show.S01E01.1080p.WEB-DL.x264-GRP", "Show.S01E02.1080p.WEB-DL.x264-GRP"},
		{"Show.S01E01.1080p.WEB-DL.x264-GRP", "Show.S01E01.2160p.WEB-DL.x264-GRP"},
		{"Show.S01E01.1080p.WEB-DL.x264-GRP", "Show.S01E01.1080p.WEB-DL.x264-GRP2"},
		{"Movie.2021.TS", "Movie.2021"},
		{"Movie.2021", "Movie.2021.TS"},
	} {
		if (ReleaseFacts{Name: c.other}).TurnedDownIn(TurnedDownKeys([]string{c.blocked})) {
			t.Errorf("%q counted as the same release as turned-down %q", c.other, c.blocked)
		}
	}
}

// What the old apps write differently for one release still matches.
func TestTurnedDownIgnoresSeparatorsCaseAndExtension(t *testing.T) {
	for _, c := range []struct{ blocked, other string }{
		{"Movie.2021.2160p.WEB-DL.DDP5.1.HDR10+.H265-GRP", "movie 2021 2160p web-dl ddp5 1 hdr10+ h265-grp"},
		{"Movie.2021.2160p.WEB-DL.H265-GRP.mkv", "Movie.2021.2160p.WEB-DL.H265-GRP"},
		{"Movie.2021.2160p.WEB-DL.H265-GRP.torrent", "Movie.2021.2160p.WEB-DL.H265-GRP.NZB"},
		{"Movie.2021.TS", "movie 2021 ts"},
	} {
		if !(ReleaseFacts{Name: c.other}).TurnedDownIn(TurnedDownKeys([]string{c.blocked})) {
			t.Errorf("%q not counted as the same release as turned-down %q", c.other, c.blocked)
		}
	}
}

// A failed download counts for its own protocol only, however the other one
// writes the name.
func TestTurnedDownFailedCountsForItsProtocol(t *testing.T) {
	list := TurnedDownKeys([]string{FailedOn("usenet", "Movie.2021.1080p.WEB-DL.H265-GRP")})
	for _, c := range []struct {
		name, protocol string
		want           bool
	}{
		{"Movie.2021.1080p.WEB-DL.H265-GRP", "usenet", true},
		{"movie 2021 1080p web-dl h265-grp", "usenet", true},
		{"Movie.2021.1080p.WEB-DL.H265-GRP", "torrent", false},
		{"movie 2021 1080p web-dl h265-grp", "torrent", false},
	} {
		if got := (ReleaseFacts{Name: c.name, Protocol: c.protocol}).TurnedDownIn(list); got != c.want {
			t.Errorf("%s %q: %v, want %v", c.protocol, c.name, got, c.want)
		}
	}
}
