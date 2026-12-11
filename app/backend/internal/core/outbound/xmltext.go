package outbound

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var charRef = regexp.MustCompile(`&#(x[0-9a-fA-F]+|[0-9]+);`)

// xmlChar says whether XML 1.0 allows r in a document.
func xmlChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= utf8.MaxRune
}

// CleanXML makes another app's answer decodable when a name or message in it
// holds text XML does not allow: such characters, references to them and
// invalid UTF-8 become with (U+FFFD, or "" to drop them), so one odd row
// never hides all the others. An answer without such text comes back as is.
func CleanXML(b []byte, with string) []byte {
	odd := func(r rune) bool { return !xmlChar(r) }
	if !utf8.Valid(b) {
		b = bytes.ToValidUTF8(b, []byte(with))
	}
	if bytes.IndexFunc(b, odd) >= 0 {
		var out strings.Builder
		for _, r := range string(b) {
			if odd(r) {
				out.WriteString(with)
			} else {
				out.WriteRune(r)
			}
		}
		b = []byte(out.String())
	}
	if bytes.Contains(b, []byte("&#")) {
		b = charRef.ReplaceAllFunc(b, func(ref []byte) []byte {
			digits, base := string(ref[2:len(ref)-1]), 10
			if digits[0] == 'x' {
				digits, base = digits[1:], 16
			}
			n, err := strconv.ParseUint(digits, base, 32)
			if err != nil || n > utf8.MaxRune || !xmlChar(rune(n)) {
				return []byte(with)
			}
			return ref
		})
	}
	return b
}

// UnmarshalXML is xml.Unmarshal for another app's answer; text XML does not
// allow shows as U+FFFD.
func UnmarshalXML(b []byte, v any) error { return xml.Unmarshal(CleanXML(b, "\uFFFD"), v) }

// UnmarshalNamesXML is UnmarshalXML for lists of release names: such text is
// dropped, as Prowlarr does, so "2160p" next to it still reads as 2160p.
func UnmarshalNamesXML(b []byte, v any) error { return xml.Unmarshal(CleanXML(b, ""), v) }
