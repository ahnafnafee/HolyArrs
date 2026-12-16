package readers

import (
	"encoding/hex"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var units = map[string]float64{
	"b": 1, "bytes": 1, "byte": 1,
	"kb": 1e3, "mb": 1e6, "gb": 1e9, "tb": 1e12,
	"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
}

// Size reads "1234", "1.4 GiB", "700MB" or "1,2 GB" into bytes. Sites that
// write GB mostly mean GiB, so GB, MB and KB count as powers of 1024 too.
func Size(s string) int64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, " ", " "))
	if s == "" {
		return 0
	}
	i := strings.IndexFunc(s, func(r rune) bool { return (r < '0' || r > '9') && r != '.' && r != ',' })
	num, unit := s, ""
	if i >= 0 {
		num, unit = strings.TrimSpace(s[:i]), strings.ToLower(strings.TrimSpace(s[i:]))
	}
	num = plainNumber(num)
	f, err := strconv.ParseFloat(num, 64)
	if err != nil || f < 0 {
		return 0
	}
	m := 1.0
	if unit != "" {
		switch unit {
		case "kb", "mb", "gb", "tb":
			unit = unit[:1] + "ib"
		}
		var ok bool
		if m, ok = units[unit]; !ok {
			return 0
		}
	}
	v := f * m
	if v > math.MaxInt64/2 {
		return 0
	}
	return int64(v)
}

// plainNumber turns "1,204.5", "1.204,5", "1,5" and "1.234.567" into a
// number Go reads. With both marks the last one is the decimal point.
func plainNumber(num string) string {
	comma, dot := strings.LastIndexByte(num, ','), strings.LastIndexByte(num, '.')
	switch {
	case comma >= 0 && dot >= 0 && comma > dot: // 1.234,5
		return strings.Replace(strings.ReplaceAll(num, ".", ""), ",", ".", 1)
	case comma >= 0 && dot >= 0:
		return strings.ReplaceAll(num, ",", "")
	case strings.Count(num, ".") > 1:
		return strings.ReplaceAll(num, ".", "")
	case strings.Count(num, ",") == 1 && len(num)-comma != 4: // 1,5
		return strings.Replace(num, ",", ".", 1)
	}
	return strings.ReplaceAll(num, ",", "")
}

// Count reads a whole number such as "1,204" or "12"; nil when there is none.
func Count(s string) *int {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f >= 0 && f < 1e9 {
		n := int(f)
		return &n
	}
	return nil
}

var dateLayouts = []string{
	time.RFC3339Nano, time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700",
	"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02",
	"2006/01/02 15:04:05", "2006/01/02 15:04", "2006/01/02", "Jan 2, 2006", "2 Jan 2006",
}

// Date reads unix seconds or a common written date, always as UTC. order
// is "mdy" for a site that writes the month first in slashed dates; the
// default is day first. A part above 12 settles it either way.
func Date(s, order string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		if n > 1e12 {
			n /= 1000 // milliseconds
		}
		return time.Unix(n, 0).UTC()
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC()
		}
	}
	return slashedDate(s, order)
}

var slashed = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})(?:,? (\d{1,2}):(\d{2})(?::(\d{2}))?)?$`)

func slashedDate(s, order string) time.Time {
	m := slashed.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}
	}
	var n [6]int
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	day, month := n[0], n[1]
	if (order == "mdy" && day <= 12) || month > 12 {
		day, month = month, day
	}
	t := time.Date(n[2], time.Month(month), day, n[3], n[4], n[5], 0, time.UTC)
	if t.Day() != day || int(t.Month()) != month {
		return time.Time{}
	}
	return t
}

// InfoHash returns a lowercase 40-character hex hash, or "".
func InfoHash(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "magnet:") {
		return magnetHash(s)
	}
	if len(s) == 40 {
		if _, err := hex.DecodeString(s); err == nil {
			return s
		}
	}
	if len(s) == 32 {
		return base32Hash(s)
	}
	return ""
}

func magnetHash(m string) string {
	u, err := url.Parse(m)
	if err != nil {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		if h, ok := strings.CutPrefix(strings.ToLower(xt), "urn:btih:"); ok {
			if h := InfoHash(h); h != "" {
				return h
			}
		}
	}
	return ""
}

func base32Hash(s string) string {
	const alpha = "abcdefghijklmnopqrstuvwxyz234567"
	var bits, n uint
	out := make([]byte, 0, 20)
	for _, r := range s {
		i := strings.IndexRune(alpha, r)
		if i < 0 {
			return ""
		}
		bits = bits<<5 | uint(i)
		n += 5
		if n >= 8 {
			out = append(out, byte(bits>>(n-8)))
			n -= 8
		}
	}
	return hex.EncodeToString(out)
}

// IMDb returns the number part of an IMDb id ("tt0111161" -> "111161").
func IMDb(s string) string {
	s = strings.TrimLeft(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "tt"), "0")
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return ""
	}
	return s
}
