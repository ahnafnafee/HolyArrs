package library

import (
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// adoptedFormat is the format word an adopted file's Release name gets: its
// extension, or for a file that may hold either kind (.m4a, .mka, .mp4)
// the codec read from its headers, so an ALAC library is known as lossless.
func adoptedFormat(abs, ext string) string {
	word := strings.ToUpper(strings.TrimPrefix(ext, "."))
	switch ext {
	case ".m4a", ".mka", ".mp4":
		if info, err := mediafiles.Inspect(abs); err == nil && info.AudioWord() != "" {
			return info.AudioWord()
		}
	}
	return word
}
