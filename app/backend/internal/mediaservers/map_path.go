package mediaservers

import (
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// MapPath turns a HolyArrs folder into the media server's path with the
// server's path map.
func MapPath(m domain.MediaServer, p string) string {
	if m.PathFrom == "" {
		return p
	}
	from := strings.TrimRight(m.PathFrom, `/\`)
	// A Windows path (drive letter or \\server) ignores case.
	if len(p) < len(from) || (p[:len(from)] != from && !(winPath(from) && strings.EqualFold(p[:len(from)], from))) ||
		(len(p) > len(from) && p[len(from)] != '/' && p[len(from)] != '\\') {
		return p
	}
	rest := p[len(from):]
	to := strings.TrimRight(m.PathTo, `/\`)
	if strings.Contains(to, "/") || strings.HasPrefix(to, "/") {
		rest = strings.ReplaceAll(rest, `\`, "/")
	} else {
		rest = strings.ReplaceAll(rest, "/", `\`)
	}
	return to + rest
}

// winPath says whether p is a Windows path: a drive letter or \\server.
func winPath(p string) bool {
	return strings.HasPrefix(p, `\\`) || len(p) >= 2 && p[1] == ':' && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z'
}
