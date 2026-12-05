package releasename

import "strings"

// splitTagPairs splits a word like "WEBDL-1080p" or "Bluray-720p" (the
// old apps' quality word) into its two tags; other words stay as they are.
func splitTagPairs(toks []string) []string {
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		if a, b, ok := strings.Cut(t, "-"); ok && a != "" && b != "" && !tagWords[strings.ToLower(t)] && (isTag(a) || isOldAppSource(a) || strings.EqualFold(a, "hybrid")) && tagRun(b) {
			out = append(out, a)
			out = append(out, strings.Split(b, "-")...)
			continue
		}
		out = append(out, t)
	}
	return out
}

// tagRun says every dash-joined part of s is a tag ("Remux-2160p").
func tagRun(s string) bool {
	for p := range strings.SplitSeq(s, "-") {
		if p == "" || !isTag(p) && !isOldAppSource(p) {
			return false
		}
	}
	return true
}

// isOldAppSource is a source word only the old apps' quality names use.
func isOldAppSource(tok string) bool {
	switch strings.ToLower(tok) {
	case "webdl", "bluray", "remux", "hdtv", "sdtv", "webrip":
		return true
	}
	return false
}
