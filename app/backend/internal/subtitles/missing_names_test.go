package subtitles

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestMissingSubtitlesIDsOnly(t *testing.T) {
	f := newFix(t)
	ts := database.FormatTime(now())
	for _, row := range []struct {
		fileID int64
		lang   string
	}{
		{f.movieFile, "es"},
		{f.ep1File, "es"},
		{f.ep1File, "de"},
	} {
		subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state)
			VALUES (?, ?, ?, ?, ?, ?, 'wish', 'fetched', 'wanted')`, ts, sysActor, ts, sysActor, row.fileID, row.lang)
	}
	h := NewHandlers(f.st, nil, &Service{Store: f.st})
	h.Metadata = metadata.Lab()
	m := http.NewServeMux()
	h.Routes(m)

	get := func(path string, wantCode int) []int64 {
		t.Helper()
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != wantCode {
			t.Fatalf("%s: status %d, want %d: %s", path, rec.Code, wantCode, rec.Body.String())
		}
		if wantCode != http.StatusOK {
			return nil
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if _, hasMissing := raw["missing"]; hasMissing {
			t.Fatalf("%s: unexpected missing key in %s", path, rec.Body.String())
		}
		if _, hasTitles := raw["titles"]; hasTitles {
			t.Fatalf("%s: unexpected titles key in %s", path, rec.Body.String())
		}
		if strings.TrimSpace(string(raw["title_ids"])) == "null" {
			t.Fatalf("%s: title_ids is null, want array", path)
		}
		var ids []int64
		if err := json.Unmarshal(raw["title_ids"], &ids); err != nil {
			t.Fatal(err)
		}
		return ids
	}

	if got := get("/api/v1/subtitles/missing?kind=episode&ids_only=1", http.StatusOK); len(got) != 1 || got[0] != f.show {
		t.Fatalf("episode ids = %v, want [%d]", got, f.show)
	}
	if got := get("/api/v1/subtitles/missing?kind=movie&ids_only=1", http.StatusOK); len(got) != 1 || got[0] != f.movie {
		t.Fatalf("movie ids = %v, want [%d]", got, f.movie)
	}
	all := get("/api/v1/subtitles/missing?ids_only=1", http.StatusOK)
	slices.Sort(all)
	wantAll := []int64{f.movie, f.show}
	slices.Sort(wantAll)
	if !slices.Equal(all, wantAll) {
		t.Fatalf("all ids = %v, want %v", all, wantAll)
	}
	if got := get("/api/v1/subtitles/missing?kind=episode&language=fr&ids_only=1", http.StatusOK); len(got) != 0 {
		t.Fatalf("fr ids = %v, want []", got)
	}
	get("/api/v1/subtitles/missing?kind=album&ids_only=1", http.StatusBadRequest)
}

// The rows page can leave out the filter's title list, and the filter can
// read the list on its own; with neither flag the reply keeps both.
func TestMissingSubtitlesTitleListApart(t *testing.T) {
	f := newFix(t)
	ts := database.FormatTime(now())
	for _, id := range []int64{f.movieFile, f.ep1File} {
		subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state)
			VALUES (?, ?, ?, ?, ?, 'es', 'wish', 'fetched', 'wanted')`, ts, sysActor, ts, sysActor, id)
	}
	// The year tells same-named titles apart; a title with no year leaves it out.
	subPinExec(t, f.st, `UPDATE titles SET year = NULL WHERE id = ?`, f.show)
	h := NewHandlers(f.st, nil, &Service{Store: f.st})
	h.Metadata = spanishNames{metadata.Lab()}
	m := http.NewServeMux()
	h.Routes(m)
	get := func(path string) map[string]json.RawMessage {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-HolyArrs-Language", "es")
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", path, rec.Code, rec.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	keys := func(raw map[string]json.RawMessage) []string {
		out := make([]string, 0, len(raw))
		for k := range raw {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	if got := keys(get("/api/v1/subtitles/missing")); !slices.Equal(got, []string{"missing", "titles", "total"}) {
		t.Fatalf("plain reply keys %v", got)
	}
	rows := get("/api/v1/subtitles/missing?titles=0")
	if got := keys(rows); !slices.Equal(got, []string{"missing", "total"}) {
		t.Fatalf("titles=0 keys %v", got)
	}
	if !strings.Contains(string(rows["missing"]), "Título 101") || string(rows["total"]) != "2" {
		t.Fatalf("titles=0 rows %s total %s", rows["missing"], rows["total"])
	}
	// ids_only=1 still wins over titles_only=1.
	if got := keys(get("/api/v1/subtitles/missing?titles_only=1&ids_only=1")); !slices.Equal(got, []string{"title_ids"}) {
		t.Fatalf("ids_only with titles_only keys %v", got)
	}
	list := get("/api/v1/subtitles/missing?titles_only=1&limit=1")
	if got := keys(list); !slices.Equal(got, []string{"titles"}) {
		t.Fatalf("titles_only keys %v", got)
	}
	var titles []MissingTitle
	if err := json.Unmarshal(list["titles"], &titles); err != nil {
		t.Fatal(err)
	}
	if len(titles) != 2 || !strings.Contains(string(list["titles"]), "Título 101") {
		t.Fatalf("titles_only list %s", list["titles"])
	}
	years := map[int64]int{}
	for _, x := range titles {
		years[x.ID] = x.Year
	}
	if years[f.movie] != 2010 || years[f.show] != 0 || strings.Contains(string(list["titles"]), `"year":0`) {
		t.Fatalf("titles_only years %s", list["titles"])
	}
	// titles_only still checks the other filters but does not narrow the list by them.
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/subtitles/missing?titles_only=1&kind=album", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("titles_only with kind=album: status %d, want 400", rec.Code)
	}
	var movieOnly []MissingTitle
	if err := json.Unmarshal(get("/api/v1/subtitles/missing?titles_only=1&kind=movie")["titles"], &movieOnly); err != nil {
		t.Fatal(err)
	}
	if len(movieOnly) != 2 {
		t.Fatalf("titles_only with kind=movie: %d titles, want both", len(movieOnly))
	}
}
