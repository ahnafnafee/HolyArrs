package library

import "strings"

// leftAlbum is the album folder (artist/album) a renamed track went out of, or
// the artist folder for a loose track; "" when it stays. Discs lie inside the album.
func leftAlbum(from, to string) string {
	old := albumFolder(from)
	if old == albumFolder(to) {
		return ""
	}
	return old
}

// albumFolder is "" for a path no media server is told: a backslash is a
// separator on a Windows one, and dots lead out of the Library folder.
func albumFolder(rel string) string {
	parts := strings.Split(rel, "/")
	parts = parts[:min(len(parts)-1, 2)]
	if len(parts) == 0 || strings.Contains(rel, "\\") {
		return ""
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return ""
		}
	}
	return strings.Join(parts, "/")
}
