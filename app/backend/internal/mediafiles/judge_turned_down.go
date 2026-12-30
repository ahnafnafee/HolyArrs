package mediafiles

import (
	"slices"
	"strings"
	"unicode"
)

// fileExtensions are what a blocklist or an indexer may leave on a release
// name that the other writes without (a file name against a torrent title).
// There is no ".ts": a name ending in TS is a telesync, not a stream file,
// and stripping it would make that release the one without the tag.
var fileExtensions = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".mpg", ".wmv", ".nzb", ".torrent"}

// turnedDownKey is a name as turned down releases are compared: only its
// letters and digits in lower case, without a file extension. Separators and
// case do not count, but a plus does, since it names another release (HDR10+
// is not HDR10, DD+ is not DD). A name of signs only is kept as it is.
func turnedDownKey(name string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, strings.ReplaceAll(withoutExtension(name), "+", "plus"))
	if key == "" {
		return name
	}
	return key
}

// withoutExtension drops a trailing video, NZB or torrent extension.
func withoutExtension(name string) string {
	lower := strings.ToLower(name)
	for _, e := range fileExtensions {
		if strings.HasSuffix(lower, e) {
			return name[:len(name)-len(e)]
		}
	}
	return name
}

// TurnedDownKeys makes the names, info hashes and FailedOn names a Slot was
// turned down for into a SlotSet.TurnedDown list. It is done once per Slot,
// so a long list costs nothing for each Release of a search.
func TurnedDownKeys(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		if protocol, name, failed := strings.Cut(n, "\x00"); failed {
			out[i] = FailedOn(protocol, turnedDownKey(name))
		} else {
			out[i] = turnedDownKey(n)
		}
	}
	return out
}

// TurnedDownIn says whether a SlotSet.TurnedDown list holds this Release. A
// name counts as the same when only its case, separators or a file extension
// differ: another indexer posts one release under a title written with dots
// or spaces, and the old apps keep the name of the file they grabbed. An
// info hash is the same whatever its case.
func (r ReleaseFacts) TurnedDownIn(list []string) bool {
	if len(list) == 0 {
		return false
	}
	key := turnedDownKey(r.Name)
	return slices.Contains(list, key) || slices.Contains(list, FailedOn(r.Protocol, key)) || slices.Contains(list, r.Name) ||
		r.InfoHash != "" && slices.Contains(list, strings.ToLower(r.InfoHash))
}
