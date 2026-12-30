package readers

import (
	"bytes"
	"encoding/json"
	htmlesc "html"
	"strconv"
	"strings"
)

// jsonRow is one entry, with the objects above it for "^name" paths.
type jsonRow struct {
	up []any // up[0] is the entry itself, up[1] the object one list above, ...
}

func jsonRows(raw []byte, path []string) ([]row, error) {
	top, err := decodeJSON(raw)
	if err != nil {
		return nil, ErrNotList
	}
	if m, isObj := top.(map[string]any); isObj {
		if _, has := m[path[0]]; !has && path[0] != "*" {
			return nil, ErrNotList // an error answer, not an empty list
		}
	}
	var out []row
	ok := walk(top, path, nil, &out)
	if !ok {
		return nil, ErrNotList
	}
	return out, nil
}

// SiteError is the site's own reason for not giving results.
type SiteError struct{ Reason string }

func (e *SiteError) Error() string { return "the site says: " + e.Reason }

// reasonAt is the text at path, on one line.
func reasonAt(v any, path string) string {
	for _, seg := range strings.Split(path, ".") {
		var ok bool
		if v, ok = step(v, seg); !ok {
			return ""
		}
	}
	s, _ := v.(string)
	s = strings.Join(strings.Fields(htmlesc.UnescapeString(s)), " ")
	return s
}

// walk follows the items path; "*" goes into every entry of a list or object.
// It reports whether the path existed, so an empty list is not an error.
func walk(v any, path []string, up []any, out *[]row) bool {
	if len(path) == 0 {
		// The path ends at the list: every entry is a row.
		x, ok := v.([]any)
		if !ok {
			return v == nil // a site that writes null for "no results"
		}
		for _, e := range x {
			*out = append(*out, jsonRow{up: append([]any{e}, up...)})
		}
		return true
	}
	seg := path[0]
	if seg == "*" {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walkInto(e, path[1:], v, up, out)
			}
			return true
		case map[string]any:
			for _, k := range sortedKeys(x) {
				walkInto(x[k], path[1:], v, up, out)
			}
			return true
		}
		return false
	}
	next, ok := step(v, seg)
	if !ok {
		// A missing last key means no results (YTS leaves "movies" out);
		// anything else missing means this is not the answer we expect.
		_, isObj := v.(map[string]any)
		return isObj
	}
	return walk(next, path[1:], up, out)
}

func walkInto(e any, rest []string, _ any, up []any, out *[]row) {
	if len(rest) == 0 {
		*out = append(*out, jsonRow{up: append([]any{e}, up...)})
		return
	}
	walk(e, rest, append([]any{e}, up...), out)
}

func step(v any, seg string) (any, bool) {
	switch x := v.(type) {
	case map[string]any:
		n, ok := x[seg]
		return n, ok
	case []any:
		i, err := strconv.Atoi(seg)
		if err != nil || i < 0 || i >= len(x) {
			return nil, false
		}
		return x[i], true
	}
	return nil, false
}

func (r jsonRow) get(path, _ string) (string, bool) {
	lvl := 0
	for strings.HasPrefix(path, "^") {
		path, lvl = path[1:], lvl+1
	}
	if lvl >= len(r.up) {
		return "", false
	}
	v := r.up[lvl]
	if path != "" && path != "." {
		for _, seg := range strings.Split(path, ".") {
			var ok bool
			if v, ok = step(v, seg); !ok {
				return "", false
			}
		}
	}
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	case nil:
		return "", false
	}
	return "", false
}

func decodeJSON(raw []byte) (any, error) {
	var top any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	err := d.Decode(&top)
	if err == nil {
		return top, nil
	}
	// Some sites write an apostrophe as \' (PHP addslashes), which strict
	// JSON rejects. Only an answer that failed is rewritten, so a valid one
	// is never touched.
	fixed, changed := unescapeApostrophes(raw)
	if !changed {
		return nil, err
	}
	top = nil
	d = json.NewDecoder(bytes.NewReader(fixed))
	d.UseNumber()
	if err := d.Decode(&top); err != nil {
		return nil, err
	}
	return top, nil
}

// unescapeApostrophes turns \' into ' inside strings. Each backslash is read
// together with the character after it, so \\' (an escaped backslash, then
// a quote) is left as it is, and every other escape is kept.
func unescapeApostrophes(raw []byte) ([]byte, bool) {
	if !bytes.Contains(raw, []byte(`\'`)) {
		return raw, false
	}
	out := make([]byte, 0, len(raw))
	inString, changed := false, false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case !inString:
			inString = c == '"'
			out = append(out, c)
		case c == '"':
			inString = false
			out = append(out, c)
		case c == '\\' && i+1 < len(raw):
			i++
			if raw[i] == '\'' {
				changed = true
			} else {
				out = append(out, '\\')
			}
			out = append(out, raw[i])
		default:
			out = append(out, c)
		}
	}
	return out, changed
}
