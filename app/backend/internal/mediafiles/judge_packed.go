package mediafiles

import (
	"path"
	"strings"
)

// packedFiles reports whether a known file list holds archive files and no
// video: the video can only be inside them. An unknown (empty) list says
// nothing.
func packedFiles(files []string) bool {
	archive := false
	for _, f := range files {
		ext := strings.ToLower(path.Ext(f))
		switch ext {
		case ".mkv", ".mp4", ".avi", ".m4v", ".mov", ".wmv", ".ts", ".m2ts", ".mpg", ".mpeg", ".webm", ".iso", ".vob", ".flv", ".mts",
			".flac", ".mp3", ".m4a", ".aac", ".ogg", ".opus", ".wav", ".wma", ".ape", ".wv", ".dsf", ".aiff":
			return false
		case ".rar", ".zip", ".7z":
			archive = true
		default:
			if len(ext) == 4 && ext[1] == 'r' && ext[2] >= '0' && ext[2] <= '9' && ext[3] >= '0' && ext[3] <= '9' {
				archive = true // .r00, .r01 ...
			}
		}
	}
	return archive
}
