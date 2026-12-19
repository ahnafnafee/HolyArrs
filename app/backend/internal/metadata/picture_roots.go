package metadata

import "strings"

// pictureRoots are the roots of stored pictures: /metadata/v1/img/, the one
// the server answers with.
var pictureRoots = []string{"/metadata/v1/img/"}

// CutPictureRoot cuts a picture root off the start of path and returns the
// rest ({kind}/{id}/{file}).
func CutPictureRoot(path string) (string, bool) {
	for _, r := range pictureRoots {
		if rest, ok := strings.CutPrefix(path, r); ok {
			return rest, true
		}
	}
	return "", false
}

// HasPictureRoot says path holds a picture root followed by sub (sub may be
// "" for any picture), anywhere in it, so a server under a sub-path counts.
func HasPictureRoot(path, sub string) bool {
	for _, r := range pictureRoots {
		if strings.Contains(path, r+sub) {
			return true
		}
	}
	return false
}
