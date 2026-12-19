package mediafiles

import (
	"bytes"
	"errors"
	"testing"
)

// A remux with many dubs and subtitles: each track entry carries the dozen
// or so elements mkvmerge writes.
func TestInspectReaderAtReadsManyTracks(t *testing.T) {
	entry := func(kind, number uint64, codec string) []byte {
		var extra [][]byte
		for _, id := range []uint32{0x73c5, 0x88, 0x55aa, 0x9c, 0x6de7, 0x55ab, 0x55ac, 0x55ae, 0x55af} {
			extra = append(extra, mkvUint(id, 0))
		}
		extra = append(extra, mkvStr(0x22b59c, "eng"), mkvStr(0x22b59d, "en"), mkvStr(0x536e, "Track"))
		return mkvEntry(kind, number, codec, extra...)
	}
	tracks := [][]byte{entry(1, 1, "V_MPEGH/ISO/HEVC")}
	for i := range 17 {
		tracks = append(tracks, entry(2, uint64(i+2), "A_EAC3"))
	}
	for i := range 140 {
		tracks = append(tracks, entry(0x11, uint64(i+19), "S_TEXT/UTF8"))
	}
	data := matroskaFixture("matroska", tracks...)

	got, err := InspectReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tracks) != 158 || got.AudioTracks != 17 || len(got.SubtitleTracks) != 140 || got.VideoCodec != "hevc" || got.Status != "complete" {
		t.Fatalf("tracks %d, audio %d, subtitles %d, video %q, status %q", len(got.Tracks), got.AudioTracks, len(got.SubtitleTracks), got.VideoCodec, got.Status)
	}
}

// Past the cap the first tracks still give the details, as for AVI and TS.
func TestInspectReaderAtKeepsFirstTracksPastTheCap(t *testing.T) {
	mkv := [][]byte{mkvEntry(1, 1, "V_MPEGH/ISO/HEVC")}
	mp4 := [][]byte{mp4Track("vide", "hvc1", "", "und")}
	for i := 1; i <= maxTracks; i++ {
		mkv = append(mkv, mkvEntry(0x11, uint64(i+1), "S_TEXT/UTF8"))
		mp4 = append(mp4, mp4Track("soun", "mp4a", "", "eng"))
	}
	for name, data := range map[string][]byte{
		"matroska": matroskaFixture("matroska", mkv...),
		"mp4":      append(mp4Box("ftyp", []byte("isom\x00\x00\x00\x00isom")), mp4Movie(mp4...)...),
	} {
		got, err := InspectReaderAt(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(got.Tracks) != maxTracks || got.VideoCodec != "hevc" || got.Status != "partial" {
			t.Fatalf("%s: %d tracks, video %q, status %q, error %v", name, len(got.Tracks), got.VideoCodec, got.Status, err)
		}
	}
}

// Skipping tracks still counts elements: a flood of empty entries is refused.
func TestInspectReaderAtRefusesMatroskaElementFlood(t *testing.T) {
	entries := make([][]byte, maxHeaderElements+1)
	for i := range entries {
		entries[i] = []byte{0xae, 0x80}
	}
	data := matroskaFixture("matroska", entries...)
	if _, err := InspectReaderAt(bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrLimit) {
		t.Fatalf("error = %v, want ErrLimit", err)
	}
}
