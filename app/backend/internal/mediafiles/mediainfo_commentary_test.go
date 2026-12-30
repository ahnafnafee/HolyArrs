package mediafiles

import (
	"bytes"
	"slices"
	"testing"
)

func TestInspectSkipsCommentaryAudioTracks(t *testing.T) {
	video := mkvEntry(1, 1, "V_MPEGH/ISO/HEVC")
	namedCommentary := mkvEntry(2, 2, "A_AC3", mkvStr(ebmlLanguageID, "fre"), mkvStr(ebmlNameID, "Director Commentary"), mkvEl(ebmlAudioID, mkvUint(ebmlChannelsID, 2)))
	flaggedCommentary := mkvEntry(2, 3, "A_AAC", mkvStr(ebmlLanguageID, "ger"), mkvUint(ebmlFlagCommentary, 1), mkvEl(ebmlAudioID, mkvUint(ebmlChannelsID, 2)))
	mainAudio := mkvEntry(2, 4, "A_DTS", mkvStr(ebmlLanguageID, "eng"), mkvEl(ebmlAudioID, mkvUint(ebmlChannelsID, 6)))
	data := mkvMovie(mkvEl(ebmlTracksID, video, namedCommentary, flaggedCommentary, mainAudio))

	got, err := InspectReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("InspectReaderAt: %v", err)
	}
	if len(got.Tracks) != 4 {
		t.Fatalf("Tracks = %d, want 4 (raw tracks preserved)", len(got.Tracks))
	}
	if !ExtraAudio(got.Tracks[1]) || !ExtraAudio(got.Tracks[2]) || ExtraAudio(got.Tracks[3]) {
		t.Fatalf("unexpected ExtraAudio flags: %+v", got.Tracks)
	}
	if got.AudioTracks != 3 {
		t.Fatalf("AudioTracks = %d, want 3 (what the file holds)", got.AudioTracks)
	}
	if !slices.Equal(got.AudioLanguages, []string{"en"}) {
		t.Fatalf("AudioLanguages = %v, want [en]", got.AudioLanguages)
	}
	if !slices.Equal(got.AudioCodecs, []string{"dts"}) {
		t.Fatalf("AudioCodecs = %v, want [dts]", got.AudioCodecs)
	}
	if !slices.Equal(got.AudioChannels, []int{6}) {
		t.Fatalf("AudioChannels = %v, want [6]", got.AudioChannels)
	}
}

func TestInspectKeepsCommentaryWhenOnlyAudio(t *testing.T) {
	video := mkvEntry(1, 1, "V_MPEGH/ISO/HEVC")
	onlyCommentary := mkvEntry(2, 2, "A_AC3", mkvStr(ebmlLanguageID, "eng"), mkvStr(ebmlNameID, "Commentary"), mkvEl(ebmlAudioID, mkvUint(ebmlChannelsID, 2)))
	data := mkvMovie(mkvEl(ebmlTracksID, video, onlyCommentary))

	got, err := InspectReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("InspectReaderAt: %v", err)
	}
	if got.AudioTracks != 1 {
		t.Fatalf("AudioTracks = %d, want 1 (fallback when only commentary)", got.AudioTracks)
	}
	if !slices.Equal(got.AudioLanguages, []string{"en"}) {
		t.Fatalf("AudioLanguages = %v, want [en]", got.AudioLanguages)
	}
}
