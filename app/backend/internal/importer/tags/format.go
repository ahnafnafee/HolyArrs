package tags

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoFormat says the file is not audio this package reads.
var ErrNoFormat = errors.New("audio format not read")

// ErrNoAudio says the file has no readable audio header: damaged or cut short.
var ErrNoAudio = errors.New("no audio header found")

// Format reads the codec and channel count of a FLAC, MP3, Ogg (Vorbis, Opus,
// FLAC) or WAV file from its header.
func Format(path string) (codec string, channels int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	b, err := head(f, 0)
	if err != nil {
		return "", 0, err
	}
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		// The tag (with a cover) can be bigger than what is read: go on after it.
		skip, ok := syncsafe(b[6:10])
		if !ok {
			return "", 0, ErrNoAudio
		}
		if b, err = head(f, int64(skip)+10); err != nil {
			return "", 0, err
		}
	}
	switch {
	case bytes.HasPrefix(b, []byte("fLaC")):
		return flacFormat(b)
	case bytes.HasPrefix(b, []byte("OggS")):
		return oggFormat(b)
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		if i := bytes.Index(b, []byte("fmt ")); i >= 0 && len(b) >= i+12 {
			return "pcm", int(binary.LittleEndian.Uint16(b[i+10:])), nil
		}
		return "", 0, ErrNoAudio
	}
	// Any data can hold bytes that look like an MP3 frame, so only .mp3 files are searched.
	if !strings.EqualFold(filepath.Ext(path), ".mp3") {
		return "", 0, ErrNoFormat
	}
	for i := 0; i+4 <= len(b); i++ {
		// Layer 3 frames only, with a real bitrate and sample rate.
		if b[i] == 0xFF && b[i+1]&0xE6 == 0xE2 && (b[i+1]>>3)&3 != 1 && b[i+2]>>4 != 0 && b[i+2]>>4 != 15 && (b[i+2]>>2)&3 != 3 {
			if b[i+3]>>6 == 3 {
				return "mp3", 1, nil
			}
			return "mp3", 2, nil
		}
	}
	return "", 0, ErrNoAudio
}

func head(f io.ReaderAt, at int64) ([]byte, error) {
	b := make([]byte, maxSync)
	n, err := f.ReadAt(b, at)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return b[:n], nil
}

// flacFormat reads the STREAMINFO block: 3 bits of channels, less one, after 20 bits of sample rate.
func flacFormat(b []byte) (string, int, error) {
	if len(b) < 42 || b[4]&0x7F != 0 {
		return "", 0, ErrNoAudio
	}
	return "flac", int(b[20]>>1&7) + 1, nil
}

func oggFormat(b []byte) (string, int, error) {
	if len(b) < 28 {
		return "", 0, ErrNoAudio
	}
	p := b[min(len(b), 27+int(b[26])):]
	switch {
	case bytes.HasPrefix(p, []byte("\x01vorbis")) && len(p) > 11:
		return "vorbis", int(p[11]), nil
	case bytes.HasPrefix(p, []byte("OpusHead")) && len(p) > 9:
		return "opus", int(p[9]), nil
	case bytes.HasPrefix(p, []byte("\x7fFLAC")) && len(p) > 13:
		return flacFormat(p[9:])
	}
	return "", 0, ErrNoFormat
}
