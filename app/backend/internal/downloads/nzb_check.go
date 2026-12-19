package downloads

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// checkNZB reads a fetched file the way an NZB reader would. A file whose
// first element is not <nzb> (a page, a Newznab error, a limit notice that
// some indexers answer with a normal status) is refused: SABnzbd would only say
// "not well-formed". The refusal is not final, as such a page is often a
// one-off, but it is not read again at once (see notAnNZB). An NZB that
// breaks later on still goes to SABnzbd, which may read it; warn says where it
// breaks (see repairNZB).
func checkNZB(b []byte) (warn string, err error) {
	if bytes.HasPrefix(b, []byte{0xff, 0xfe}) || bytes.HasPrefix(b, []byte{0xfe, 0xff}) {
		return "", nil // UTF-16: left for SABnzbd to read
	}
	root, warn := readNZB(b)
	if root == "nzb" {
		return warn, nil
	}
	if m := nzbErrorTag.FindSubmatch(b); m != nil && root == "error" {
		return "", notAnNZB{"the Source answered with an error instead of the NZB: " + htmlText(m[1]), true}
	}
	return "", notAnNZB{msg: "the Source answered with something other than an NZB file (a page or an error), so it was not sent to SABnzbd"}
}

// repairNZB fixes the one slip some indexers make, a bare "&" in a subject or
// name, which SABnzbd refuses as not well-formed. The copy is used only when it
// then reads cleanly; anything else goes on as it came.
func repairNZB(b []byte) ([]byte, bool) {
	var out bytes.Buffer
	out.Grow(len(b) + 64)
	changed := false
	for i, c := range b {
		if c == '&' && !entityAt(b[i+1:]) {
			out.WriteString("&amp;")
			changed = true
			continue
		}
		out.WriteByte(c)
	}
	if !changed {
		return b, false
	}
	if root, warn := readNZB(out.Bytes()); root != "nzb" || warn != "" {
		return b, false
	}
	return out.Bytes(), true
}

// entityAt says whether b starts with the rest of an entity: "amp;", or "#" plus decimal or "x" plus hex digits and ";".
var entityRest = regexp.MustCompile(`^(#[0-9]+|#x[0-9a-fA-F]+|[A-Za-z_][A-Za-z0-9_.-]*);`)

func entityAt(b []byte) bool {
	if len(b) > 40 {
		b = b[:40]
	}
	return entityRest.Match(b)
}

// readNZB gives the first element's name and, for an NZB that breaks later
// on, where it breaks.
func readNZB(b []byte) (root, warn string) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = true
	// Only the structure is checked, so any declared charset is read byte by
	// byte as Latin-1, which keeps every tag and quote where it was.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return charmap.ISO8859_1.NewDecoder().Reader(r), nil }
	for {
		tok, err := d.Token()
		if err != nil {
			if root == "" || errors.Is(err, io.EOF) {
				return root, ""
			}
			line, col := d.InputPos()
			return root, fmt.Sprintf("the NZB may be damaged near line %d, column %d (%v)", line, col, err)
		}
		if s, ok := tok.(xml.StartElement); ok && root == "" {
			if root = s.Name.Local; root != "nzb" {
				return root, ""
			}
		}
	}
}

var nzbErrorTag = regexp.MustCompile(`(?s)<error\b[^>]*\bdescription="([^"]*)"`)

func htmlText(b []byte) string {
	var s string
	if xml.Unmarshal([]byte("<a>"+string(b)+"</a>"), &s) != nil || s == "" {
		return string(b)
	}
	return s
}

var secretParam = regexp.MustCompile(`(?i)\b(apikey|api_key|r|i|key|token|passkey|uid|session)(=|"\s*:\s*")[^&"'\s<>]+`)

// nzbSnippet is the start of a refused answer for the log, on one line and
// with key-like link values hidden, so a report shows what the Source sent.
func nzbSnippet(b []byte) string {
	if len(b) > 300 {
		b = b[:300]
	}
	s := strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "?")), " ")
	return strconv.Quote(secretParam.ReplaceAllString(s, "${1}${2}hidden"))
}

// gunzipNZB unpacks a file a Source sent still gzipped (a .nzb.gz with no
// Content-Encoding), so it can be read like any NZB. Anything else is kept.
func gunzipNZB(b []byte, limit int64) []byte {
	if !bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
		return b
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return b
	}
	out, err := io.ReadAll(io.LimitReader(z, limit+1))
	if err != nil || int64(len(out)) > limit || len(out) == 0 {
		return b
	}
	return out
}
