package tags

import (
	"bytes"
	"testing"
)

// The album artist id, as Picard and beets write it in each format, is kept
// apart from the track's artist ids.
func TestAlbumArtistID(t *testing.T) {
	const band, guest = "a1b2c3d4-0000-4000-8000-000000000001", "a1b2c3d4-0000-4000-8000-000000000002"
	for name, file := range map[string][]byte{
		"flac": flac("MUSICBRAINZ_ARTISTID="+guest, "MUSICBRAINZ_ALBUMARTISTID="+band),
		"mp3": append(id3(4, [2]string{"TXXX", "MusicBrainz Artist Id\x00" + guest},
			[2]string{"TXXX", "MusicBrainz Album Artist Id\x00" + band}), 0xFF, 0xFB),
		"m4a": m4a(true, freeform("MusicBrainz Artist Id", guest), freeform("MusicBrainz Album Artist Id", band)),
	} {
		got, err := Read(bytes.NewReader(file))
		if err != nil || got.ArtistID != guest || got.AlbumArtistID != band {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	// A duet album lists both; a value that is no id is dropped.
	got, _ := Read(bytes.NewReader(flac("MUSICBRAINZ_ALBUMARTISTID=" + band + "; " + guest)))
	if got.AlbumArtistID != band+" "+guest {
		t.Errorf("duet: %+v", got)
	}
	got, _ = Read(bytes.NewReader(flac("MUSICBRAINZ_ALBUMARTISTID=Various Artists")))
	if got.AlbumArtistID != "" {
		t.Errorf("bad id kept: %+v", got)
	}
}
