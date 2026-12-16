package importer

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// picardMP3 writes a tiny MP3 tagged the way Picard tags one: text frames,
// TXXX ids and the recording id in a UFID frame (owner, NUL, id).
func picardMP3(t *testing.T, path, artistID, groupID, recordingID string) {
	t.Helper()
	var body bytes.Buffer
	frame := func(id string, data []byte) {
		body.WriteString(id)
		_ = binary.Write(&body, binary.BigEndian, uint32(len(data)))
		body.Write([]byte{0, 0})
		body.Write(data)
	}
	frame("TPE1", []byte("\x03Somebody"))
	frame("TALB", []byte("\x03Something"))
	frame("TXXX", []byte("\x03MusicBrainz Artist Id\x00"+artistID))
	frame("TXXX", []byte("\x03MusicBrainz Release Group Id\x00"+groupID))
	frame("UFID", []byte("http://musicbrainz.org\x00"+recordingID))
	n := body.Len()
	out := append([]byte("ID3"), 3, 0, 0, byte(n>>21&0x7F), byte(n>>14&0x7F), byte(n>>7&0x7F), byte(n&0x7F))
	out = append(append(append(out, body.Bytes()...), 0xFF, 0xFB), make([]byte, 512)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A Picard-tagged MP3 with wrong words and no track number is placed by its
// recording id alone, like the same FLAC file (#1076).
func TestByHandMusicMP3RecordingID(t *testing.T) {
	w := musicSetup(t)
	picardMP3(t, filepath.Join(w.in, "ids", "x.mp3"), "e0000000-0000-4000-8000-000000000001",
		"e0000000-0000-4000-8000-0000000000a2", "00000002-0000-4000-8000-000000000003")
	got := w.scan(t, w.in)
	if g := got["ids/x.mp3"].Guess; g.TitleID != w.artist || g.AlbumID != w.album || g.Track != 3 || g.SlotID != w.slots[2] || g.Confidence != 1 {
		t.Fatalf("mp3 recording id: %+v", g)
	}
}
