package tags

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// rawID3 builds an ID3v2 tag from frames whose bodies are given as is (no
// encoding byte is added), for frames such as UFID that have none.
func rawID3(ver byte, frames ...[2]string) []byte {
	var body bytes.Buffer
	for _, f := range frames {
		body.WriteString(f[0])
		switch ver {
		case 2:
			n := len(f[1])
			body.Write([]byte{byte(n >> 16), byte(n >> 8), byte(n)})
		case 3:
			_ = binary.Write(&body, binary.BigEndian, uint32(len(f[1])))
			body.Write([]byte{0, 0})
		default:
			body.Write(ss(len(f[1])))
			body.Write([]byte{0, 0})
		}
		body.WriteString(f[1])
	}
	body.Write(make([]byte, 16))
	out := append([]byte("ID3"), ver, 0, 0)
	out = append(out, ss(body.Len())...)
	return append(append(out, body.Bytes()...), 0xFF, 0xFB)
}

// Picard, beets and Mp3tag keep an MP3's MusicBrainz recording id in a UFID
// frame owned by http://musicbrainz.org (#1076).
func TestMP3RecordingIDFromUFID(t *testing.T) {
	const rec = "a1b2c3d4-0000-4000-8000-000000000004"
	const mb = "http://musicbrainz.org\x00"
	for _, tc := range []struct {
		name   string
		tag    []byte
		want   string
		wantOK bool
	}{
		{"v2.3", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", mb + rec}), rec, true},
		{"v2.4", rawID3(4, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", mb + rec}), rec, true},
		{"v2.2", rawID3(2, [2]string{"TT2", "\x03Tide"}, [2]string{"UFI", mb + rec}), rec, true},
		{"upper case", rawID3(3, [2]string{"UFID", mb + "A1B2C3D4-0000-4000-8000-000000000004"}), rec, true},
		{"only frame", rawID3(3, [2]string{"UFID", mb + rec}), rec, true},
		{"txxx fallback", rawID3(3, [2]string{"TXXX", "\x03MusicBrainz Track Id\x00" + rec}), rec, true},
		{"another owner", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", "http://www.cddb.com/id3/taginfo1.html\x00" + rec}), "", true},
		{"no owner end", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", "http://musicbrainz.org" + rec}), "", true},
		{"not an id", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", mb + "12345"}), "", true},
		{"empty", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"UFID", ""}), "", true},
		{"release track id stays out", rawID3(3, [2]string{"TIT2", "\x03Tide"}, [2]string{"TXXX", "\x03MusicBrainz Release Track Id\x00" + rec}), "", true},
	} {
		got, err := Read(bytes.NewReader(tc.tag))
		if (err == nil) != tc.wantOK || got.RecordingID != tc.want {
			t.Errorf("%s: recording %q err %v, want %q", tc.name, got.RecordingID, err, tc.want)
		}
	}
	// The first recording id wins: UFID first, a later TXXX does not replace it.
	got, _ := Read(bytes.NewReader(rawID3(3, [2]string{"UFID", mb + rec},
		[2]string{"TXXX", "\x03MusicBrainz Track Id\x00a1b2c3d4-0000-4000-8000-0000000000ff"})))
	if got.RecordingID != rec {
		t.Fatalf("first id lost: %q", got.RecordingID)
	}
}
