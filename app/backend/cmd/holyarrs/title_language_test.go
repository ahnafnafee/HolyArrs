package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// languageTMDB answers movies 11 and 12 and show 21 with their Spanish
// translations, and season 1 of the show in English and in Spanish. hits
// counts page reads; the reader's-language logo read is its own call, made
// once per title and language, and not counted.
func languageTMDB(t *testing.T, hits *atomic.Int32) *metadata.TMDB {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/images") {
			_, _ = w.Write([]byte(`{"logos":[]}`))
			return
		}
		hits.Add(1)
		switch r.URL.Path {
		case "/3/genre/movie/list", "/3/genre/tv/list":
			_, _ = w.Write([]byte(`{"genres":[{"id":18,"name":"Drama"}]}`))
		case "/3/movie/11":
			_, _ = w.Write([]byte(`{"id":11,"title":"Eleven","original_title":"Once","original_language":"es","overview":"English story","tagline":"English tag",
				"release_date":"2024-05-01","genres":[{"name":"Drama"}],
				"recommendations":{"results":[{"id":12,"title":"Twelve","release_date":"2024-05-01","poster_path":"/p.jpg","genre_ids":[18]},
					{"id":41,"title":"Forty-one","release_date":"2024-05-01","poster_path":"/p.jpg","genre_ids":[18]}]},
				"translations":{"translations":[{"iso_639_1":"es","iso_3166_1":"ES","data":{"title":"Once","overview":"Historia","tagline":"Lema"}}]}}`))
		case "/3/movie/12":
			_, _ = w.Write([]byte(`{"id":12,"title":"Twelve","overview":"Twelve story","release_date":"2024-05-01",
				"translations":{"translations":[{"iso_639_1":"es","iso_3166_1":"MX","data":{"title":"Doce","overview":""}}]}}`))
		case "/3/tv/21":
			_, _ = w.Write([]byte(`{"id":21,"name":"Twenty-one","overview":"Show story","seasons":[{"season_number":1,"episode_count":2}]}`))
		case "/3/tv/21/season/1":
			if r.URL.Query().Get("language") == "es-ES" {
				_, _ = w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Piloto","overview":"Empieza"},{"episode_number":2,"name":"Episodio 2","overview":""}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Pilot","overview":"It starts","runtime":42},{"episode_number":2,"name":"Two","overview":"It goes on"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return &metadata.TMDB{BaseURL: srv.URL + "/3", Access: func(context.Context) (string, error) { return "fake-read-value", nil }, Gap: time.Millisecond}
}

// askIn asks url with the given request headers and answers the body.
func askIn(t *testing.T, url string, header map[string]string) ([]byte, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d %s", url, resp.StatusCode, b)
	}
	return b, resp.Header
}

type titleTextAnswer struct {
	Name          string `json:"name"`
	Overview      string `json:"overview"`
	Tagline       string `json:"tagline"`
	OriginalTitle string `json:"original_title"`
	Similar       []struct {
		TMDBID string `json:"tmdb_id"`
		Name   string `json:"name"`
	} `json:"similar"`
}

func titleText(t *testing.T, url string, header map[string]string) titleTextAnswer {
	t.Helper()
	b, _ := askIn(t, url, header)
	var a titleTextAnswer
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// route: GET /api/v1/metadata/{kind}/{tmdb_id}
func TestMetadataDetailsInPersonsLanguage(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv, _ := discoverRig(t, languageTMDB(t, &hits))
	url := srv.URL + "/api/v1/metadata/movie/11"
	en := titleText(t, url, nil)
	if en.Name != "Eleven" || en.Overview != "English story" || en.Tagline != "English tag" || en.OriginalTitle != "Once" {
		t.Fatalf("English page %+v", en)
	}
	es := titleText(t, url, map[string]string{"X-HolyArrs-Language": "es"})
	// The original title equals the shown name, so it is not repeated.
	if es.Name != "Once" || es.Overview != "Historia" || es.Tagline != "Lema" || es.OriginalTitle != "" {
		t.Fatalf("Spanish page %+v", es)
	}
	// The browser's language counts when the app sends none.
	if b := titleText(t, url, map[string]string{"Accept-Language": "es-MX,es;q=0.9"}); b.Name != "Once" {
		t.Fatalf("browser Spanish %+v", b)
	}
	// No German text: English, and nothing asked outside again.
	before := hits.Load()
	if de := titleText(t, url, map[string]string{"X-HolyArrs-Language": "de"}); de.Name != "Eleven" || de.Overview != "English story" || de.OriginalTitle != "Once" {
		t.Fatalf("German page %+v", de)
	}
	if hits.Load() != before {
		t.Fatalf("a kept page asked outside again: %d -> %d", before, hits.Load())
	}
	// The recommended title shows its Spanish name once its own page was read.
	titleText(t, srv.URL+"/api/v1/metadata/movie/12", nil)
	es = titleText(t, url, map[string]string{"X-HolyArrs-Language": "es"})
	if len(es.Similar) != 2 || es.Similar[0].Name != "Doce" || es.Similar[1].Name != "Forty-one" {
		t.Fatalf("similar row %+v", es.Similar)
	}
	if en := titleText(t, url, nil); en.Similar[0].Name != "Twelve" {
		t.Fatalf("English similar row %+v", en.Similar)
	}
}

// A page kept before titles carried their texts is read again for a
// non-English person, so they see their language at once.
func TestMetadataDetailsKeptWithoutTexts(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv, s := discoverRig(t, languageTMDB(t, &hits))
	metadata.KeepOnDisk(context.Background(), s, "details|movie|11", metadata.Details{LogosRead: true, DiscoverItem: metadata.DiscoverItem{TMDBID: "11", Kind: "movie", Name: "Eleven", Overview: "English story", Genres: []string{}}})
	url := srv.URL + "/api/v1/metadata/movie/11"
	if en := titleText(t, url, nil); en.Name != "Eleven" || hits.Load() != 0 {
		t.Fatalf("English from the kept page: %+v, %d asks", en, hits.Load())
	}
	if es := titleText(t, url, map[string]string{"X-HolyArrs-Language": "es"}); es.Name != "Once" || es.Overview != "Historia" {
		t.Fatalf("Spanish page %+v", es)
	}
}

// Reading a kept page again for its texts never costs the page: a refused
// or missing answer still shows the kept one, in English.
func TestMetadataDetailsKeptWithoutTextsSourceRefuses(t *testing.T) {
	t.Parallel()
	for _, status := range []int{401, 404} {
		// A fresh kept page, and one a day old (due to be read again anyway).
		for _, age := range []time.Duration{0, 48 * time.Hour} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
			t.Cleanup(srv.Close)
			p := &metadata.TMDB{BaseURL: srv.URL + "/3", Access: func(context.Context) (string, error) { return "fake-read-value", nil }, Gap: time.Millisecond}
			api, s := discoverRig(t, p)
			at := time.Now().Add(-age)
			b, _ := json.Marshal(metadata.Kept[metadata.Details]{V: metadata.Details{DiscoverItem: metadata.DiscoverItem{TMDBID: "11", Kind: "movie", Name: "Eleven", Genres: []string{}},
				Videos: []metadata.DetailVideo{{Key: "abcdefgh"}}}, At: at})
			if err := (metadata.LookupCache{Store: s}).Put(context.Background(), "details|movie|11", b, at, time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if es := titleText(t, api.URL+"/api/v1/metadata/movie/11", map[string]string{"X-HolyArrs-Language": "es"}); es.Name != "Eleven" {
				t.Fatalf("%d, %v old: kept page %+v", status, age, es)
			}
		}
	}
}

// route: GET /api/v1/titles?grid=1
// The Library list shows kept names in the person's language, like Explore
// and the title page; it never asks outside and the stored record stays English.
func TestLibraryTitlesInPersonsLanguage(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv, _ := discoverRig(t, languageTMDB(t, &hits))
	// Keep the Spanish texts with the title's details first.
	_ = titleText(t, srv.URL+"/api/v1/metadata/movie/11", map[string]string{"X-HolyArrs-Language": "es"})
	before := hits.Load()
	entryAt := func(path string, header map[string]string) (name, overview string) {
		b, h := askIn(t, srv.URL+path, header)
		if !strings.Contains(h.Get("Vary"), "X-HolyArrs-Language") {
			t.Errorf("%s Vary %q", path, h.Get("Vary"))
		}
		var w struct {
			Titles []struct {
				Name     string            `json:"name"`
				Overview string            `json:"overview"`
				Kind     string            `json:"kind"`
				IDs      map[string]string `json:"ids"`
			} `json:"titles"`
		}
		if err := json.Unmarshal(b, &w); err != nil {
			t.Fatal(err)
		}
		for _, ti := range w.Titles {
			if ti.Kind == "movie" && ti.IDs["tmdb"] == "11" {
				return ti.Name, ti.Overview
			}
		}
		t.Fatalf("no movie 11 in %s: %+v", path, w.Titles)
		return "", ""
	}
	if name, ov := entryAt("/api/v1/titles?grid=1", map[string]string{"X-HolyArrs-Language": "es"}); name != "Once" || ov != "Historia" {
		t.Fatalf("Spanish Library grid %q / %q", name, ov)
	}
	if name, ov := entryAt("/api/v1/titles", map[string]string{"X-HolyArrs-Language": "es"}); name != "Once" || ov != "Historia" {
		t.Fatalf("Spanish Library list %q / %q", name, ov)
	}
	if name, _ := entryAt("/api/v1/titles?grid=1", nil); name != "M11" {
		t.Fatalf("English Library grid %q", name)
	}
	b, h := askIn(t, srv.URL+"/api/v1/titles/1", map[string]string{"X-HolyArrs-Language": "es"})
	if !strings.Contains(h.Get("Vary"), "X-HolyArrs-Language") {
		t.Errorf("/api/v1/titles/1 Vary %q", h.Get("Vary"))
	}
	var one titleTextAnswer
	if err := json.Unmarshal(b, &one); err != nil {
		t.Fatal(err)
	}
	if one.Name != "Once" || one.Overview != "Historia" {
		t.Fatalf("Spanish GET title %+v", one)
	}
	if hits.Load() != before {
		t.Fatalf("Library reads asked outside: %d -> %d", before, hits.Load())
	}
}

// Adding a movie keeps its TMDB translations right away (without opening its
// detail page first), returns the caller's language, and publishes the
// canonical English TitleView on /live so other people's pages stay neutral.
func TestAddAndEditTitleLanguageAndLivePublish(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := languageTMDB(t, &hits)
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	p.Disk = metadata.LookupCache{Store: s}
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "library_folders", &mediafiles.LibraryFolder{
			Path: t.TempDir(), Kind: "movie", Label: "Movies", Health: "ok", SameDiskAs: []int64{},
		}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	q := jobs.New(s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	hub := webserver.NewLiveHub(webserver.LiveOptions{Heartbeat: time.Second})
	t.Cleanup(hub.Close)
	var mu sync.Mutex
	var published []TitleView
	hub.Tap(func(topic string, data json.RawMessage) {
		if topic != "title" {
			return
		}
		var tv TitleView
		if json.Unmarshal(data, &tv) == nil {
			mu.Lock()
			published = append(published, tv)
			mu.Unlock()
		}
	})
	srv := httptest.NewServer(routes(buildHandlers(services{Store: s, Queue: q, Live: hub, Metadata: p, Version: "test"}), config{}))
	t.Cleanup(srv.Close)

	send := func(method, path, body string, want int) []byte {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-HolyArrs-Language", "es")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, out)
		}
		return out
	}

	// Add movie 12 without visiting /api/v1/metadata/movie/12 first.
	var added struct {
		Title TitleView `json:"title"`
	}
	if err := json.Unmarshal(send(http.MethodPost, "/api/v1/titles", `{"id":"tmdb:12","search_on_add":false}`, http.StatusCreated), &added); err != nil {
		t.Fatal(err)
	}
	if added.Title.Name != "Doce" {
		t.Fatalf("POST /titles Spanish name %q, want Doce", added.Title.Name)
	}
	// The Library grid immediately shows Spanish without another TMDB call.
	before := hits.Load()
	b, _ := askIn(t, srv.URL+"/api/v1/titles?grid=1", map[string]string{"X-HolyArrs-Language": "es"})
	var grid struct {
		Titles []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"titles"`
	}
	if err := json.Unmarshal(b, &grid); err != nil {
		t.Fatal(err)
	}
	if len(grid.Titles) != 1 || grid.Titles[0].Name != "Doce" || hits.Load() != before {
		t.Fatalf("Spanish grid after add: %+v (hits %d -> %d)", grid.Titles, before, hits.Load())
	}
	// Edit in Spanish: HTTP response is Spanish, live broadcast stays English.
	var edited struct {
		Title TitleView `json:"title"`
	}
	if err := json.Unmarshal(send(http.MethodPut, "/api/v1/titles/"+strconv.FormatInt(added.Title.ID, 10), `{"keep_up_to_date":false}`, http.StatusOK), &edited); err != nil {
		t.Fatal(err)
	}
	if edited.Title.Name != "Doce" {
		t.Fatalf("PUT /titles Spanish name %q, want Doce", edited.Title.Name)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(published) != 2 {
		t.Fatalf("live published %d title events, want 2: %+v", len(published), published)
	}
	for i, tv := range published {
		if tv.Name != "Twelve" {
			t.Errorf("live event %d published localized name %q, want canonical English Twelve", i, tv.Name)
		}
	}
}

// route: GET /api/v1/metadata/show/{tmdb_id}/seasons/{number}
func TestMetadataSeasonInPersonsLanguage(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv, _ := discoverRig(t, languageTMDB(t, &hits))
	url := srv.URL + "/api/v1/metadata/show/21/seasons/1"
	type episodes struct {
		Episodes []metadata.DetailEpisode `json:"episodes"`
	}
	read := func(header map[string]string) []metadata.DetailEpisode {
		b, h := askIn(t, url, header)
		if !strings.Contains(h.Get("Vary"), "X-HolyArrs-Language") {
			t.Errorf("Vary %q", h.Get("Vary"))
		}
		var e episodes
		_ = json.Unmarshal(b, &e)
		return e.Episodes
	}
	es := read(map[string]string{"X-HolyArrs-Language": "es"})
	if len(es) != 2 || es[0].Name != "Piloto" || es[0].Overview != "Empieza" || es[0].Runtime != 42 || es[1].Name != "Episodio 2" || es[1].Overview != "It goes on" {
		t.Fatalf("Spanish season %+v", es)
	}
	if en := read(nil); en[0].Name != "Pilot" || en[0].Overview != "It starts" {
		t.Fatalf("English season %+v", en)
	}
}

// route: GET /api/v1/library/search
// route: GET /api/v1/search/suggest
// route: GET /api/v1/search
// Search's "In your Library" row, live-search suggestions and plain search
// show kept localized names and logos in the person's language.
func TestSearchLibraryAndSuggestInPersonsLanguage(t *testing.T) {
	t.Parallel()
	var searchLang atomic.Value
	tmdbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/3/genre/movie/list", "/3/genre/tv/list":
			_, _ = w.Write([]byte(`{"genres":[{"id":18,"name":"Drama"}]}`))
		case "/3/movie/11":
			_, _ = w.Write([]byte(`{"id":11,"title":"Eleven","original_title":"Once","original_language":"es","overview":"English story","tagline":"English tag",
				"release_date":"2024-05-01","genres":[{"name":"Drama"}],
				"belongs_to_collection":{"id":77,"name":"Eleven Collection"},
				"translations":{"translations":[{"iso_639_1":"es","iso_3166_1":"ES","data":{"title":"Once","overview":"Historia","tagline":"Lema"}}]}}`))
		case "/3/movie/11/images":
			_, _ = w.Write([]byte(`{"logos":[]}`))
		case "/3/collection/77":
			_, _ = w.Write([]byte(`{"id":77,"name":"Eleven Collection","parts":[{"id":11,"title":"Eleven","release_date":"2024-05-01","genre_ids":[18]}]}`))
		case "/3/search/movie":
			lang := r.URL.Query().Get("language")
			searchLang.Store(lang)
			name := "Eleven"
			if lang == "es-ES" {
				name = "Once"
			}
			// "onc" also finds a movie outside the Library, listed first.
			first := ""
			if r.URL.Query().Get("query") == "onc" {
				first = `{"id":9912,"title":"Once Again","release_date":"2023-05-01","genre_ids":[18]},`
			}
			_, _ = w.Write([]byte(`{"results":[` + first + `{"id":11,"title":"` + name + `","release_date":"2024-05-01","genre_ids":[18]}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(tmdbSrv.Close)
	p := &metadata.TMDB{BaseURL: tmdbSrv.URL + "/3", Access: func(context.Context) (string, error) { return "fake-read-value", nil }, Gap: time.Millisecond}
	srv, s := discoverRig(t, p)
	// Populate kept texts for movie 11 ("Eleven" / Spanish "Once").
	titleText(t, srv.URL+"/api/v1/metadata/movie/11", nil)
	now := database.FormatTime(time.Now().UTC())
	// Update discoverRig's existing movie 11 row and seed both es and en card_art
	// so requests never spawn an async background drain during test teardown.
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE titles SET name = 'Eleven', sort_name = 'eleven', year = 2024, aliases = '["Once"]', genres = '["Drama"]', people = '["Elena Cruz"]', backdrop = 'https://image.tmdb.org/t/p/w1280/en-bg.jpg', logo = 'https://image.tmdb.org/t/p/w500/en-logo.png' WHERE kind = 'movie' AND json_extract(source_ids, '$.tmdb') = '11'`); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO card_art (kind, tmdb_id, lang, art, logo, has_title, fetched_at)
			VALUES ('movie', '11', 'es', 'https://image.tmdb.org/t/p/w780/es-clean.jpg', 'https://image.tmdb.org/t/p/w500/es-logo.png', 0, ?),
			       ('movie', '11', 'en', 'https://image.tmdb.org/t/p/w780/en-clean.jpg', 'https://image.tmdb.org/t/p/w500/en-pick.png', 0, ?)`, now, now); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	type searchTitle struct {
		Name     string `json:"name"`
		Logo     string `json:"logo"`
		Backdrop string `json:"backdrop"`
	}
	type libResp struct {
		Titles []searchTitle `json:"titles"`
		People []struct {
			Name   string `json:"name"`
			Titles []struct {
				Name string `json:"name"`
			} `json:"titles"`
		} `json:"people"`
	}
	askLib := func(q string, header map[string]string) libResp {
		t.Helper()
		b, h := askIn(t, srv.URL+"/api/v1/library/search?"+q, header)
		if !strings.Contains(h.Get("Vary"), "X-HolyArrs-Language") {
			t.Errorf("library/search Vary %q missing X-HolyArrs-Language", h.Get("Vary"))
		}
		var out libResp
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	esLib := askLib("q=eleven", map[string]string{"X-HolyArrs-Language": "es"})
	if len(esLib.Titles) != 1 || esLib.Titles[0].Name != "Once" || esLib.Titles[0].Logo != "https://image.tmdb.org/t/p/w500/es-logo.png" || esLib.Titles[0].Backdrop != "https://image.tmdb.org/t/p/w1280/en-bg.jpg" {
		t.Fatalf("Spanish library search: %+v", esLib.Titles)
	}
	enLib := askLib("q=eleven", nil)
	if len(enLib.Titles) != 1 || enLib.Titles[0].Name != "Eleven" || enLib.Titles[0].Logo != "https://image.tmdb.org/t/p/w500/en-logo.png" || enLib.Titles[0].Backdrop != "https://image.tmdb.org/t/p/w1280/en-bg.jpg" {
		t.Fatalf("English library search: %+v", enLib.Titles)
	}
	// People results in library search also carry the localized title name.
	esPeople := askLib("q=elena&kind=people", map[string]string{"X-HolyArrs-Language": "es"})
	if len(esPeople.People) != 1 || len(esPeople.People[0].Titles) != 1 || esPeople.People[0].Titles[0].Name != "Once" {
		t.Fatalf("Spanish library search people: %+v", esPeople.People)
	}

	type suggestResp struct {
		Items []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
			Sub  string `json:"sub"`
		} `json:"items"`
	}
	askSuggest := func(q string, header map[string]string) suggestResp {
		t.Helper()
		b, _ := askIn(t, srv.URL+"/api/v1/search/suggest?"+q, header)
		var out suggestResp
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// Both English and localized queries return the localized Library title in Spanish.
	for _, q := range []string{"q=eleven&kind=movie", "q=once&kind=movie"} {
		esSug := askSuggest(q, map[string]string{"X-HolyArrs-Language": "es"})
		if len(esSug.Items) != 1 || esSug.Items[0].Name != "Once" {
			t.Fatalf("Spanish search suggest (%s): %+v", q, esSug.Items)
		}
	}
	// The Library's title is ranked by the name shown, so it stays above an
	// outside movie that matches the typed words just as well.
	if got := askSuggest("q=onc&kind=movie", map[string]string{"X-HolyArrs-Language": "es"}); len(got.Items) != 2 || got.Items[0].Name != "Once" || got.Items[1].Name != "Once Again" {
		t.Fatalf("Spanish suggestion order: %+v", got.Items)
	}
	enSug := askSuggest("q=eleven&kind=movie", nil)
	if len(enSug.Items) != 1 || enSug.Items[0].Name != "Eleven" {
		t.Fatalf("English search suggest: %+v", enSug.Items)
	}
	esSugPerson := askSuggest("q=elena&kind=people", map[string]string{"X-HolyArrs-Language": "es"})
	if len(esSugPerson.Items) != 1 || !strings.Contains(esSugPerson.Items[0].Sub, "Once") {
		t.Fatalf("Spanish search suggest person subline: %+v", esSugPerson.Items)
	}

	// Plain search localizes Library titles, sets Vary, and passes language to TMDB searches.
	b, h := askIn(t, srv.URL+"/api/v1/search?q=drama+movies+from+2024", map[string]string{"X-HolyArrs-Language": "es"})
	if !strings.Contains(h.Get("Vary"), "X-HolyArrs-Language") {
		t.Errorf("plain search Vary %q missing X-HolyArrs-Language", h.Get("Vary"))
	}
	var plain libResp
	if err := json.Unmarshal(b, &plain); err != nil {
		t.Fatal(err)
	}
	if len(plain.Titles) != 1 || plain.Titles[0].Name != "Once" || plain.Titles[0].Logo != "https://image.tmdb.org/t/p/w500/es-logo.png" {
		t.Fatalf("Spanish plain search library titles: %+v", plain.Titles)
	}

	// plainMore series search passes the request language to TMDB Search.
	searchLang.Store("")
	askIn(t, srv.URL+"/api/v1/search?q=Once+collection", map[string]string{"X-HolyArrs-Language": "es"})
	if got, _ := searchLang.Load().(string); got != "es-ES" {
		t.Fatalf("series plain search sent language %q, want es-ES", got)
	}

	// plainMore movie name search passes the request language to TMDB Search.
	searchLang.Store("")
	askIn(t, srv.URL+"/api/v1/search?q=Once+movie+from+2024", map[string]string{"X-HolyArrs-Language": "es"})
	if got, _ := searchLang.Load().(string); got != "es-ES" {
		t.Fatalf("name plain search sent language %q, want es-ES", got)
	}
}
