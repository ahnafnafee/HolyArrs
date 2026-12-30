package mediaservers

import (
	"errors"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

var (
	ErrDuplicatePath = errors.New("use each HolyArrs path only once")
	ErrFirstPath     = errors.New("keep the first path pair or clear the extra path mappings too")
)

func setPathMappings(m *domain.MediaServer, in Input) error {
	from, to := strings.TrimSpace(in.PathFrom), strings.TrimSpace(in.PathTo)
	if !in.pathPairSet && in.PathFrom == "" && in.PathTo == "" {
		from, to = m.PathFrom, m.PathTo
	}
	extras := in.ExtraPathMappings
	if extras == nil {
		// Older clients only know about the first pair.
		extras = m.ExtraPathMappings
	}
	if (from == "") != (to == "") {
		return ErrPathMap
	}
	// Promoting a row here would drop another mapping on each repeated request.
	if from == "" && len(extras) != 0 {
		return ErrFirstPath
	}
	rows := make([]domain.MediaServerPath, len(extras))
	for i, row := range extras {
		row.PathFrom = strings.TrimSpace(row.PathFrom)
		row.PathTo = strings.TrimSpace(row.PathTo)
		if row.PathFrom == "" || row.PathTo == "" {
			return ErrPathMap
		}
		source := strings.TrimRight(row.PathFrom, `/\`)
		if sameSource(source, strings.TrimRight(from, `/\`)) {
			return ErrDuplicatePath
		}
		for _, prev := range rows[:i] {
			if sameSource(source, strings.TrimRight(prev.PathFrom, `/\`)) {
				return ErrDuplicatePath
			}
		}
		rows[i] = row
	}
	m.PathFrom, m.PathTo, m.ExtraPathMappings = from, to, rows
	return nil
}

func sameSource(a, b string) bool {
	return a == b || winPath(a) && strings.EqualFold(a, b)
}

// MapPath applies the longest whole-folder match once, even when the
// destination itself matches another source.
func MapPath(m domain.MediaServer, p string) string {
	best := -1
	var to string
	consider := func(from, target string) {
		if from == "" {
			return
		}
		from = strings.TrimRight(from, `/\`)
		n := len(from)
		if n <= best || n > len(p) || (n < len(p) && p[n] != '/' && p[n] != '\\') {
			return
		}
		if sameSource(from, p[:n]) {
			best, to = n, target
		}
	}
	consider(m.PathFrom, m.PathTo)
	for _, row := range m.ExtraPathMappings {
		consider(row.PathFrom, row.PathTo)
	}
	if best < 0 {
		return p
	}
	rest := p[best:]
	folder := strings.TrimRight(to, `/\`)
	if strings.HasPrefix(to, "/") || strings.Contains(folder, "/") { // "/" alone is the server's root
		rest = strings.ReplaceAll(rest, `\`, "/")
	} else {
		rest = strings.ReplaceAll(rest, "/", `\`)
	}
	return folder + rest
}

// winPath says whether p is a Windows path: a drive letter or \\server.
func winPath(p string) bool {
	return strings.HasPrefix(p, `\\`) || len(p) >= 2 && p[1] == ':' && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z'
}
