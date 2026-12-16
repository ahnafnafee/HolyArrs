package mediafiles

import "testing"

// #1293: music patterns can name what each disc is.
func TestMediumFormat(t *testing.T) {
	s := NamingDefaults()
	s.DiscFolders, s.DiscFolderPattern = true, "{medium_format} {disc}"
	s.AlbumFolderPattern = "{album} [{medium_format}]"
	f := TrackFacts{Artist: "The Lab Lanterns", Album: "Long Night", Disc: 2, Discs: 2, Track: 4, Title: "Second Wind", Ext: ".flac",
		DiscFormats: []string{"CD", `12" Vinyl`}}
	if got, want := TrackPath(s, "Lab", f), "Lab/Long Night [CD]/12' Vinyl 2/04 - Second Wind.flac"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	f.DiscFormats = nil
	if got, want := TrackPath(s, "Lab", f), "Lab/Long Night/Disc 2/04 - Second Wind.flac"; got != want {
		t.Errorf("unknown: got %q, want %q", got, want)
	}
	s.DiscFolderPattern = "{Medium Format} {medium:00}"
	f.DiscFormats = []string{"CD", "CD"}
	if got := DiscFolder(s, f); got != "CD 02" {
		t.Errorf("their words: %q", got)
	}
	if err := s.Validate(); err != nil {
		t.Error(err)
	}
}
