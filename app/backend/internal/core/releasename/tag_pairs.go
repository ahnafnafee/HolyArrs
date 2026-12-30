package releasename

import (
	"regexp"
	"slices"
	"strings"
)

// splitTagPairs splits a word like "WEBDL-1080p" or "Bluray-720p" (the
// old apps' quality word) into its two tags, and a list like "HEVC/2160p"
// into its parts; other words stay as they are. A size in a list counts only
// when the name has no other: "BDRip 1080p [2160p, Remaster]" is 1080p. Of
// two in lists ("1080p/2160p") the lower stays.
func splitTagPairs(toks []string) []string {
	out := make([]string, 0, len(toks))
	var listed []int // where out holds a size from a list
	own := false
	for i, t := range toks {
		if a, b, ok := strings.Cut(t, "-"); ok && a != "" && b != "" && !tagWords[strings.ToLower(t)] && (isTag(a) || isOldAppSource(a) || strings.EqualFold(a, "hybrid")) && tagRun(b) {
			out = append(out, a)
			out = append(out, strings.Split(b, "-")...)
			own = own || slices.ContainsFunc(strings.Split(t, "-"), func(p string) bool { return writtenSize(p) > 0 })
			continue
		}
		parts := specList(t)
		if parts == nil {
			out = append(out, t)
			own = own || writtenSize(t) > 0 || bareSize(toks, i)
			continue
		}
		for _, p := range parts {
			if writtenSize(p) > 0 {
				listed = append(listed, len(out))
			}
			out = append(out, p)
		}
	}
	low := -1
	for _, i := range listed {
		if !own && (low < 0 || writtenSize(out[i]) < writtenSize(out[low])) {
			low = i
		}
	}
	for _, i := range slices.Backward(listed) {
		if i != low {
			out = slices.Delete(out, i, i+1)
		}
	}
	return out
}

// specList cuts a word Russian trackers join with "/" or "," ("265/2160p" of
// "[H.265/2160p]", "HEVC/2160p/HDR", "HDR10,") when one part is a written
// size, a codec or an HDR word; nil for any other word, so "AC/DC" and
// "Ukr/Eng" stay whole. "4K" counts beside a slash only: after a comma an
// edition can follow it ("4K, Remaster").
func specList(tok string) []string {
	if !strings.ContainsAny(tok, "/,") {
		return nil
	}
	parts := strings.FieldsFunc(tok, func(c rune) bool { return c == '/' || c == ',' })
	if slices.ContainsFunc(parts, func(p string) bool {
		p = strings.ToLower(p)
		return writtenSize(p) > 0 || codecWords[p] != "" || rangeWords[p] || reCodecNum.MatchString(p) || (p == "4k" || p == "uhd") && strings.Contains(tok, "/")
	}) {
		return parts
	}
	return nil
}

// reCodecNum is "x265", or the "265" left of "H.265".
var reCodecNum = regexp.MustCompile(`^[hx]?26[45]$`)

var rangeWords = setOf("hdr", "hdr10", "hdr10+", "hdr10plus", "hlg", "dv", "dovi", "sdr")

// bareSize says toks[i] is a size without its "p" next to a source or size
// word ("BDRip 1080"), as readQuality reads it.
func bareSize(toks []string, i int) bool {
	near := func(j int) bool { return j >= 0 && j < len(toks) && sourceOrRes(strings.ToLower(toks[j])) }
	return reResBare.MatchString(toks[i]) && (near(i-1) || near(i+1))
}

// writtenSize is the resolution a word gives in numbers ("2160p",
// "1920x1080", "WEB1080p"), or 0.
func writtenSize(t string) int {
	t = strings.ToLower(t)
	if m := reGlued.FindStringSubmatch(t); m != nil {
		t = m[2]
	}
	if m := reResAny.FindStringSubmatch(t); m != nil {
		return atoi(m[1])
	}
	if m := reResPixel.FindStringSubmatch(t); m != nil && len(t) >= 7 {
		return pixelRes(atoi(m[1]), atoi(m[2]))
	}
	return 0
}

// splitSources cuts a source word out of a joined one ("CAMRip," or
// "CAMRip/H" of "[CAMRip/H.264/1080p]"), so a cam is not taken for a TV copy
// of its size. It is only for words after the title; "Web," stays, as an
// episode can be called that.
func splitSources(low []string) []string {
	out := make([]string, 0, len(low))
	for _, t := range low {
		parts := strings.FieldsFunc(t, func(c rune) bool { return c == '/' || c == ',' })
		if len(parts) > 0 && parts[0] != t && slices.ContainsFunc(parts, func(p string) bool { _, ok := sourceRank[p]; return ok && p != "web" }) {
			out = append(out, parts...)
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
