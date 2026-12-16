package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1293: an imported track lands in the disc folder its Pressing names,
// and the multi-disc track pattern can use the word too.
func TestAlbumTrackFileDiscFormat(t *testing.T) {
	ns := mediafiles.NamingDefaults()
	ns.DiscFolders, ns.DiscFolderPattern = true, "{medium_format} {disc}"
	at := AlbumTarget{ArtistFolder: "The Lab Lanterns", Artist: "The Lab Lanterns", Album: "Long Night", Year: 2025, Naming: &ns,
		DiscFormats: []string{"CD", `12" Vinyl`}}
	for _, c := range []struct {
		disc int
		want string
	}{
		{1, "The Lab Lanterns/Long Night (2025)/CD 1/04 - Second Wind.flac"},
		{2, "The Lab Lanterns/Long Night (2025)/12' Vinyl 2/04 - Second Wind.flac"},
	} {
		if got := at.trackFile(Track{Disc: c.disc, Number: 4, Name: "Second Wind"}, ".flac", 2, ""); got != c.want {
			t.Errorf("disc %d: got %q, want %q", c.disc, got, c.want)
		}
	}
	ns.DiscFolders, ns.MultiDiscTrackPattern = false, "{medium_format}{disc}-{track} - {track_title}"
	if got, want := at.trackFile(Track{Disc: 2, Number: 4, Name: "Second Wind"}, ".flac", 2, ""), "The Lab Lanterns/Long Night (2025)/12' Vinyl2-04 - Second Wind.flac"; got != want {
		t.Errorf("track pattern: got %q, want %q", got, want)
	}
	at.KeepNames = true
	ns.DiscFolders = true
	if got, want := at.trackFile(Track{Disc: 1, Number: 1, Name: "x"}, ".flac", 2, "/dl/01 own.flac"), "The Lab Lanterns/Long Night (2025)/CD 1/01 own.flac"; got != want {
		t.Errorf("kept name: got %q, want %q", got, want)
	}
}
