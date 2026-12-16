package releasename

import "testing"

func TestIssue1706IndexerTagIsNotGroup(t *testing.T) {
	for _, c := range []struct{ name, group string }{
		{"Tracker.2024.S02E02.Ontological.Shock.1080p.AMZN.WEB-DL.DDP5.1.H.264-NTb-4P", "NTb"},
		{"Tracker.2024.S03E04.No.Man's.Land.1080p.AMZN.WEB-DL.DDP5.1.H.264-playWEB;", "playWEB"},
		{"Movie.2024.1080p.WEB-DL.H.264-NTb-4Planet", "NTb"},
		{"Movie.2024.1080p.WEB-DL.H.264-FLUX-Rakuten", "FLUX"},
		{"Movie.2024.1080p.BluRay.x264-SPARKS-AsRequested-xpost", "SPARKS"},
		{"Movie.2024.1080p.WEB-DL.H.264-NTb", "NTb"},
		{"Show.S01E01.1080p.WEB.h264-RP", ""}, // only a tag left: no group
		{"Some.Movie.2024.1080p.WEB-DL.x264-GROUP!", "GROUP"},
	} {
		if g := Parse(c.name, Hints{}).Group.Value; g != c.group {
			t.Errorf("%s: group %q, want %q", c.name, g, c.group)
		}
	}
}
