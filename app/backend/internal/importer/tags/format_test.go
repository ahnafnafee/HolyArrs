package tags

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFormat(t *testing.T) {
	flac := append([]byte("fLaC\x00\x00\x00\x22"), make([]byte, 34)...)
	flac[20] = 1 << 1 // two channels
	id3 := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 4}, 0, 0, 0, 0)
	ogg := append([]byte("OggS"), make([]byte, 22)...)
	ogg = append(ogg, 1, 19)
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00")
	for name, c := range map[string]struct {
		b     []byte
		codec string
		ch    int
		err   error
	}{
		"flac":        {flac, "flac", 2, nil},
		"flac id3":    {append(append([]byte{}, id3...), flac...), "flac", 2, nil},
		"mp3 stereo":  {append(append([]byte{}, id3...), 0xFF, 0xFB, 0x90, 0x00), "mp3", 2, nil},
		"mp3 mono":    {[]byte{0xFF, 0xFB, 0x90, 0xC0}, "mp3", 1, nil},
		"opus":        {append(append([]byte{}, ogg...), "OpusHead\x01\x02"...), "opus", 2, nil},
		"vorbis":      {append(append([]byte{}, ogg...), "\x01vorbis\x00\x00\x00\x00\x06\x00"...), "vorbis", 6, nil},
		"wav":         {wav, "pcm", 2, nil},
		"cut flac":    {[]byte("fLaC"), "", 0, ErrNoAudio},
		"empty tag":   {id3, "", 0, ErrNoAudio},
		"other":       {[]byte("hello there"), "", 0, ErrNoAudio},
		"empty":       {nil, "", 0, ErrNoAudio},
		"cut ogg":     {[]byte("OggS"), "", 0, ErrNoAudio},
		"cut id3 tag": {[]byte("ID3\x03\x00\x00\x7f\x7f\x7f\x7f"), "", 0, ErrNoAudio},
	} {
		p := filepath.Join(t.TempDir(), "f.mp3")
		if err := os.WriteFile(p, c.b, 0o600); err != nil {
			t.Fatal(err)
		}
		if codec, ch, err := Format(p); codec != c.codec || ch != c.ch || !errors.Is(err, c.err) {
			t.Errorf("%s: %q %d %v", name, codec, ch, err)
		}
	}
	// Bytes like an MP3 frame in another type of file are not MP3.
	p := filepath.Join(t.TempDir(), "f.wma")
	if err := os.WriteFile(p, []byte{0xFF, 0xFB, 0x90, 0x00}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Format(p); !errors.Is(err, ErrNoFormat) {
		t.Errorf("wma: %v", err)
	}
}
