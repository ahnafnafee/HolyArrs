package importer

import (
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ErrNoFormat says AudioFormat does not read this type of file.
var ErrNoFormat = tags.ErrNoFormat

// AudioFormat reads a music file's codec and channels ("2.0"; "" when not told) from its header.
func AudioFormat(path string) (codec, channels string, err error) {
	n := 0
	switch strings.ToLower(filepath.Ext(path)) {
	case ".m4a", ".m4b", ".mp4":
		i, err := mediafiles.Inspect(path)
		if err != nil {
			return "", "", err
		}
		if len(i.AudioCodecs) == 0 {
			return "", "", tags.ErrNoAudio
		}
		codec, n = i.AudioCodecs[0], i.AudioChannels[0]
	default:
		if codec, n, err = tags.Format(path); err != nil {
			return "", "", err
		}
	}
	if n > 0 {
		channels = channelWords(n)
	}
	return codec, channels, nil
}
