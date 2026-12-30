package subtitles

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/translate/faketranslator"
)

// The whole way of a subdl subtitle: offered, chosen, turned down and used
// for a translation, always under its number, also after the settings
// changed.
func TestSubdlSubtitleKeepsItsNumber(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s, q := withTranslator(t, f, &faketranslator.OpenAI{})
	const first, second = "made-up-first-key", "made-up-second-key"
	site := &fakesite.Subdl{Key: first, Quota: 9, AccountLinks: true, Subs: []fakesite.Sub{
		{ID: "3197-3290", Kind: "movie", Language: "en", Title: "The Lantern", Year: 2010, Release: "The.Lantern.2010.1080p.BluRay.x264-GRP", Text: fakesite.Cue("made up", 1000)},
	}}
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	row, err := AddSite(ctx, f.st, s.Vault, SiteInput{Kind: "subdl", URL: srv.URL + "/api/v1", AllowLocalNetwork: true, APIKey: first,
		Limits: &SiteLimits{GapMS: 1, PerWindow: 1000, WindowSeconds: 3600}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	m := http.NewServeMux()
	NewHandlers(f.st, s.Vault, s).Routes(m)
	file, title := "/api/v1/files/"+itoa(f.movieFile), "/api/v1/titles/"+itoa(f.movie)
	get := func(method, path, body string, want int) string {
		t.Helper()
		code, out := call(m, method, path, body)
		if code != want || strings.Contains(out, first) || strings.Contains(out, second) {
			t.Fatalf("%s %s: %d %s", method, path, code, out)
		}
		return out
	}

	wishAll(t, f, Want{Language: "en"})
	if out := get("POST", file+"/subtitles/choices", "{}", 200); !strings.Contains(out, `"key":"3197-3290"`) {
		t.Fatalf("choices %s", out)
	}
	get("POST", file+"/subtitles/choose", `{"site": "`+row.Name+`", "key": "3197-3290"}`, 200)
	if out := get("GET", title+"/subtitles", "", 200); !strings.Contains(out, `"site_key":"3197-3290"`) {
		t.Fatalf("saved %s", out)
	}

	// A translation takes its text from the site, and still can after the
	// settings changed while it waited.
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM subtitles")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	en := f.abs("The Lantern (2010)/The Lantern (2010) 1080p BluRay.en.srt")
	if err := os.Remove(en); err != nil {
		t.Fatal(err)
	}
	*q = nil
	wishAll(t, f, Want{Language: "pt-br", TranslateFrom: "en"})
	if res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System); err != nil || len(*q) != 1 || (*q)[0].kind != KindTranslate {
		t.Fatalf("no translation asked for: %+v %v %+v", res.Outcomes, err, *q)
	}
	p := (*q)[0].params
	if b, _ := json.Marshal(p); p["site_key"] != "3197-3290" || strings.Contains(string(b), first) {
		t.Fatalf("params %s", b)
	}
	site.Key = second
	if _, err := EditSite(ctx, f.st, s.Vault, row.ID, SiteInput{Kind: "subdl", Name: row.Name, URL: srv.URL + "/api/v1", AllowLocalNetwork: true, APIKey: second,
		Limits: &SiteLimits{GapMS: 1, PerWindow: 1000, WindowSeconds: 3600}}, domain.System); err != nil {
		t.Fatal(err)
	}
	r := &jobs.Run{Job: jobs.Job{Subject: &domain.Subject{Type: "file", ID: f.movieFile}, Params: p}}
	if err := s.handleTranslate(ctx, r); err != nil {
		t.Fatal(err)
	}

	// Turned down once, it is not taken again.
	wishAll(t, f, Want{Language: "en"})
	get("POST", file+"/subtitles/choose", `{"site": "`+row.Name+`", "key": "3197-3290"}`, 200)
	var id int64
	if err := f.st.Read().QueryRow("SELECT id FROM subtitles WHERE site_key = '3197-3290' AND state = 'present'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	get("POST", "/api/v1/subtitles/"+itoa(id)+"/turn-down", `{"reason": "test"}`, 204)
	var key string
	if err := f.st.Read().QueryRow("SELECT site_key FROM subtitle_turned_down").Scan(&key); err != nil || key != "3197-3290" {
		t.Fatalf("turned down as %q %v", key, err)
	}
	if res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System); err != nil || len(res.Outcomes) != 1 || res.Outcomes[0].Result == "saved" {
		t.Fatalf("taken again: %+v %v", res.Outcomes, err)
	}
	if _, err := os.Stat(en); err == nil {
		t.Fatal("the turned-down subtitle is back")
	}
}
