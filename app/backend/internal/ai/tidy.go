package ai

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// drop are answer fields an AI never needs: pictures, links, file paths
// and other bulk.
var drop = []string{"poster", "backdrop", "artwork", "art", "logo", "still", "photo", "picture", "image", "thumb", "avatar",
	"url", "path", "import_folder", "hash", "cover", "trailer", "color", "colour", "client_item", "streaming", "fresh", "swarm", "files", "links", "blur"}

// keepTextMax is the cap for text inside a kept answer: a link may be
// long, but it is the answer, not bulk.
const keepTextMax = 8192

// Tidy keeps an answer small and safe to hand an AI: no picture or link
// fields, short lists, short text without control or invisible characters.
func Tidy(v any, depth int) any { return tidyKeep(v, depth, listMax, nil, false) }

// tidy is Tidy with lists of up to most items.
func tidy(v any, depth, most int) any { return tidyKeep(v, depth, most, nil, false) }

// tidyKeep is tidy with a per-tool keep list: keys named in keep pass
// through even when they hold a drop word, and a kept subtree gets a
// generous text cap and no list cap, because for that tool it is the
// answer, not bulk. A nil keep list is plain tidy.
func tidyKeep(v any, depth, most int, keep map[string]bool, kept bool) any {
	if depth > 6 {
		return nil
	}
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			lk := strings.ToLower(k)
			inKeep := keep[lk]
			if !inKeep && slices.ContainsFunc(drop, func(d string) bool { return strings.Contains(lk, d) }) {
				continue
			}
			if t := tidyKeep(val, depth+1, most, keep, kept || inKeep); t != nil {
				out[clean(k, 64)] = t
			}
		}
		return out
	case []any:
		out := []any{}
		for _, val := range x {
			if !kept && len(out) == most {
				break
			}
			if t := tidyKeep(val, depth+1, most, keep, kept); t != nil {
				out = append(out, t)
			}
		}
		return out
	case string:
		if kept {
			return clean(x, keepTextMax)
		}
		return clean(x, TextMax)
	}
	return v
}

// clean drops control and invisible (zero-width, direction) characters
// and cuts s to max characters.
func clean(s string, max int) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		if c == utf8.RuneError || (unicode.IsControl(c) && c != '\n') || unicode.Is(unicode.Cf, c) || c == ' ' || c == ' ' {
			continue
		}
		if n == max {
			b.WriteString("…")
			break
		}
		b.WriteRune(c)
		n++
	}
	return strings.TrimSpace(b.String())
}
