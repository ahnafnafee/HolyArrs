package webserver

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, p string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
	return w
}

func TestServesBuiltFilesAndFallsBack(t *testing.T) {
	root := get(t, "/")
	if root.Code != 200 || !strings.Contains(root.Body.String(), "/_app/immutable/") {
		t.Fatalf("/: %d", root.Code)
	}
	for _, p := range []string{"/library", "/settings/sign-in", "/library/12"} {
		if w := get(t, p); w.Code != 200 || w.Body.String() != root.Body.String() {
			t.Errorf("%s: %d, want the app page", p, w.Code)
		}
	}
	for _, p := range []string{"/missing.css", "/_app/immutable/nope.js", "/api/v1/nope", "/live"} {
		if w := get(t, p); w.Code != 404 {
			t.Errorf("%s: %d, want 404", p, w.Code)
		}
	}
	var asset string
	_ = fs.WalkDir(Files, "_app/immutable", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && asset == "" {
			asset = "/" + p
		}
		return nil
	})
	if asset == "" {
		t.Fatal("no built assets; run npm run build in web/app")
	}
	if w := get(t, asset); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("%s: %d %q", asset, w.Code, w.Header().Get("Cache-Control"))
	}
	if w := get(t, "/"); w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("page cache: %q", w.Header().Get("Cache-Control"))
	}
}

// TestNoBannedWords keeps upstream coined words out of everything the app ships.
func TestNoBannedWords(t *testing.T) {
	banned := []string{"Monitored", "Activity", "Wanted", "Cutoff", "Quality Profile", "Root Folder", "Download Client",
		"Interactive Search", "Manual Import", "Grabbed", "Connections", "Discover", "Collections"}
	n := 0
	_ = fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		// vendor: third-party code (hls.js), not the app's words (as check-words.mjs).
		if err == nil && d.IsDir() && p == "vendor" {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".js")) {
			return nil
		}
		b, _ := fs.ReadFile(Files, p)
		n++
		for _, w := range banned {
			if strings.Contains(string(b), w) {
				t.Errorf("%s uses the word %q", p, w)
			}
		}
		return nil
	})
	if n == 0 {
		t.Fatal("no app files checked")
	}
}

func TestServesUnderAURLBase(t *testing.T) {
	h := UnderURLBase("/holyarrs", Handler())
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}
	page := get("/holyarrs/library/12").Body.String()
	if !strings.Contains(page, `"/holyarrs/_app/immutable/`) || strings.Contains(page, `"/_app/`) || !strings.Contains(page, `base: "/holyarrs"`) ||
		!strings.Contains(page, `href="/holyarrs/brand/`) {
		t.Fatalf("page links not under the base:\n%s", page)
	}
	var css string
	_ = fs.WalkDir(Files, "_app/immutable/assets", func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".css") {
			css = "/" + p
		}
		return nil
	})
	w := get("/holyarrs" + css)
	if w.Code != 200 || strings.Contains(w.Body.String(), "url(/_app/") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("css %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	// Split scripts list the chunks they preload from the root.
	var js string
	_ = fs.WalkDir(Files, "_app/immutable/entry", func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".js") {
			if b, _ := fs.ReadFile(Files, p); strings.Contains(string(b), `"/_app/`) {
				js = "/" + p
			}
		}
		return nil
	})
	if js != "" {
		w := get("/holyarrs" + js)
		if w.Code != 200 || strings.Contains(w.Body.String(), `"/_app/`) || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("script %s %d %s", js, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if get("/library").Code != 404 {
		t.Fatal("outside the base served")
	}
}

func TestServeBrotli(t *testing.T) {
	fsys := fstest.MapFS{"a.js": {Data: []byte("plain")}, "a.js.br": {Data: []byte("BR")}, "b.css": {Data: []byte("x")}}
	try := func(name, enc string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/"+name, nil)
		r.Header.Set("Accept-Encoding", enc)
		if !ServeBrotli(w, r, fsys, name) {
			return nil
		}
		return w
	}
	w := try("a.js", "gzip, deflate, br")
	if w == nil || w.Body.String() != "BR" || w.Header().Get("Content-Encoding") != "br" || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("brotli copy not served: %+v", w)
	}
	if try("a.js", "gzip") != nil || try("b.css", "br") != nil {
		t.Fatal("served brotli where it should not")
	}
	// Second request with If-None-Match returns 304.
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("ServeBrotli missing ETag")
	}
	w2 := httptest.NewRecorder()
	r2 := httptest.NewRequest(http.MethodGet, "/a.js", nil)
	r2.Header.Set("Accept-Encoding", "br")
	r2.Header.Set("If-None-Match", etag)
	if !ServeBrotli(w2, r2, fsys, "a.js") || w2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on matching ETag, got %d", w2.Code)
	}
}

func TestCacheHeadersPreservesAcceptEncodingVary(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Add("Vary", "Accept-Encoding")
	CacheHeaders(w, "private, no-cache", false)
	if n := len(w.Header().Values("Vary")); n != 2 {
		t.Fatalf("Vary on %d lines, want what was there and one more", n)
	}
	joined := strings.ToLower(strings.Join(w.Header().Values("Vary"), ", "))
	for _, want := range []string{"accept-encoding", "cookie", "authorization", "x-holyarrs-language", "accept-language"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("Vary %q missing %q", joined, want)
		}
	}
}

// TestOldPluginsAddressForwards: /plugins became /add-ons; bookmarks and their sub-paths forward, under a URL base too.
func TestOldPluginsAddressForwards(t *testing.T) {
	for p, want := range map[string]string{"/plugins": "/add-ons", "/plugins/": "/add-ons", "/plugins/player/watch?x=1": "/add-ons/player/watch?x=1"} {
		w := get(t, p)
		if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want %q", p, w.Code, w.Header().Get("Location"), want)
		}
	}
	w := httptest.NewRecorder()
	UnderURLBase("/holyarrs", Handler()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/holyarrs/plugins/a/b", nil))
	if w.Header().Get("Location") != "/holyarrs/add-ons/a/b" {
		t.Errorf("under a base: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := get(t, "/add-ons"); w.Code != 200 {
		t.Errorf("/add-ons: %d", w.Code)
	}
}

// An installed app takes its name from the manifest, not the page title. Its
// addresses are relative, so they stay under the URL base (#1859).
func TestInstalledAppNameUnderAURLBase(t *testing.T) {
	h := UnderURLBase("/holyarrs", Handler())
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}
	page := get("/holyarrs/").Body.String()
	for _, want := range []string{`href="/holyarrs/brand/manifest.json" crossorigin="use-credentials"`, `name="apple-mobile-web-app-title" content="HolyArrs"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %s", want)
		}
	}
	var m struct {
		Name  string `json:"name"`
		Short string `json:"short_name"`
		Start string `json:"start_url"`
		Scope string `json:"scope"`
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	at, _ := url.Parse("https://home.test/holyarrs/brand/manifest.json")
	if err := json.Unmarshal(get(at.Path).Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	under := func(ref string) string {
		u, err := at.Parse(ref)
		if err != nil {
			t.Fatal(err)
		}
		return u.Path
	}
	if m.Name != "HolyArrs" || m.Short != "HolyArrs" || under(m.Start) != "/holyarrs/" || under(m.Scope) != "/holyarrs/" || len(m.Icons) == 0 {
		t.Fatalf("manifest: %+v", m)
	}
	for _, i := range m.Icons {
		if w := get(under(i.Src)); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Errorf("icon %s: %d", i.Src, w.Code)
		}
	}
}
