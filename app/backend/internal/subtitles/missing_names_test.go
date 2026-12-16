package subtitles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// spanishNames keeps a Spanish name for every title.
type spanishNames struct{ *metadata.Static }

func (spanishNames) KeptText(_ context.Context, _, id, lang string) (metadata.TitleText, bool) {
	return metadata.TitleText{Name: "Título " + id}, lang == "es"
}

// The missing list and its title filter name titles in the page's language
// (#2053); English and a name the user set stay as stored.
func TestMissingSubtitlesInPageLanguage(t *testing.T) {
	f := newFix(t)
	ts := database.FormatTime(now())
	for _, id := range []int64{f.movieFile, f.ep1File} {
		subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state)
			VALUES (?, ?, ?, ?, ?, 'es', 'wish', 'fetched', 'wanted')`, ts, sysActor, ts, sysActor, id)
	}
	subPinExec(t, f.st, "UPDATE titles SET custom_name = name WHERE id = ?", f.show)
	h := NewHandlers(f.st, nil, &Service{Store: f.st})
	h.Metadata = spanishNames{metadata.Lab()}
	m := http.NewServeMux()
	h.Routes(m)
	get := func(lang string) string {
		r := httptest.NewRequest("GET", "/api/v1/subtitles/missing", nil)
		r.Header.Set("X-HolyArrs-Language", lang)
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, r)
		return rec.Body.String()
	}
	if es := get("es"); strings.Count(es, "Título 101") != 2 || strings.Contains(es, "The Lantern") || strings.Count(es, "Quiet Harbour") != 2 {
		t.Fatalf("es: %s", es)
	}
	if en := get("en"); strings.Count(en, "The Lantern") != 2 {
		t.Fatalf("en: %s", en)
	}
}
