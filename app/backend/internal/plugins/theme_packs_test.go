package plugins_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// themeServer hosts themes.json and .theme files over https.
type themeServer struct {
	srv   *httptest.Server
	priv  ed25519.PrivateKey
	pub   ed25519.PublicKey
	mu    sync.Mutex
	files map[string][]byte
}

func newThemeServer(t *testing.T) *themeServer {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	ts := &themeServer{pub: pub, priv: priv, files: map[string][]byte{}}
	ts.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.mu.Lock()
		b, ok := ts.files[strings.TrimPrefix(r.URL.Path, "/")]
		ts.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(ts.srv.Close)
	return ts
}

func (ts *themeServer) set(name string, b []byte) {
	ts.mu.Lock()
	ts.files[name] = b
	ts.mu.Unlock()
}

// publish signs a list naming each pack and serves the packs.
func (ts *themeServer) publish(t *testing.T, counter uint64, packs map[string][]byte) []byte {
	t.Helper()
	var entries []plugins.Entry
	for key, b := range packs {
		id, ver, _ := strings.Cut(key, "@")
		entries = append(entries, plugins.Entry{ID: id, Version: ver, SHA256: packSum(b), Size: int64(len(b)), Name: strings.ToUpper(id[:1]) + id[1:]})
		ts.set("themes/"+id+"-"+ver+".theme", b)
	}
	l, err := plugins.SignList(ts.priv, plugins.List{Kind: plugins.KindThemes, Counter: counter, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	ts.set("themes.json", l)
	return l
}

func (ts *themeServer) packs(t *testing.T) *plugins.ThemePacks {
	return &plugins.ThemePacks{Dir: t.TempDir(), ListURL: ts.srv.URL + "/", Keys: []ed25519.PublicKey{ts.pub},
		Engine: &plugins.Engine{HTTP: ts.srv.Client()}}
}

func packSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func webp(n int) []byte {
	b := make([]byte, max(n, 16))
	copy(b, "RIFF")
	copy(b[8:], "WEBP")
	return b
}

func mp4(n int) []byte {
	b := make([]byte, max(n, 16))
	copy(b[4:], "ftypisom")
	return b
}

func themeJSON(id string) []byte {
	return []byte(`{"format":1,"id":"` + id + `","name":"` + id + ` theme","version":"1.0.0","light":{"bg":"#ffffff","text":"#000000"},"dark":{"bg":"#000000","text":"#ffffff"}}`)
}

type zfile struct {
	name string
	body []byte
	mode fs.FileMode
}

func zipOf(t *testing.T, files ...zfile) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		if f.mode != 0 {
			h.SetMode(f.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(f.body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func oceanPack(t *testing.T, extra ...zfile) []byte {
	files := append([]zfile{{name: "theme.json", body: themeJSON("ocean")}, {name: "assets/", body: nil},
		{name: "assets/light.webp", body: webp(2000)}, {name: "assets/dark.mp4", body: mp4(5000)}, {name: "assets/fish/clown.webp", body: webp(100)}}, extra...)
	return zipOf(t, files...)
}

func TestThemePackInstallServeUpdateRemove(t *testing.T) {
	ts := newThemeServer(t)
	v1 := oceanPack(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": v1})
	p := ts.packs(t)
	mux := http.NewServeMux()
	(&plugins.ThemePackHandlers{Packs: p}).Routes(mux)

	l := p.List(context.Background())
	if l.Error != "" || len(l.Packs) != 1 || l.Packs[0].State != "available" || l.Packs[0].Name != "Ocean" {
		t.Fatalf("list before install: %+v", l)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/theme-packs/ocean", nil))
	if rec.Code != 200 {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	th := p.Themes()
	if len(th) != 1 || th[0].ID != "ocean" || th[0].AssetBase != "/api/v1/public/theme-assets/ocean/1.0.0/" || len(th[0].Assets) != 3 {
		t.Fatalf("themes: %+v", th)
	}

	get := func(url, rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", url, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	base := "/api/v1/public/theme-assets/ocean/1.0.0/"
	r := get(base+"assets/light.webp", "")
	if r.Code != 200 || r.Header().Get("Content-Type") != "image/webp" || r.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(r.Header().Get("Cache-Control"), "immutable") || r.Body.Len() != 2000 {
		t.Fatalf("webp: %d %v len %d", r.Code, r.Header(), r.Body.Len())
	}
	r = get(base+"assets/dark.mp4", "bytes=0-99")
	if r.Code != http.StatusPartialContent || r.Header().Get("Content-Type") != "video/mp4" || r.Body.Len() != 100 ||
		r.Header().Get("Content-Range") != "bytes 0-99/5000" {
		t.Fatalf("range: %d %v len %d", r.Code, r.Header(), r.Body.Len())
	}
	if r := get(base+"assets/fish/clown.webp", ""); r.Code != 200 {
		t.Fatalf("fish: %d", r.Code)
	}
	for _, u := range []string{base + "assets/missing.webp", base + "theme.json", base + "state.json",
		"/api/v1/public/theme-assets/ocean/0.9.0/assets/light.webp", "/api/v1/public/theme-assets/nope/1.0.0/assets/light.webp",
		base + "assets/../theme.json", base + "..%2fstate.json"} {
		if r := get(u, ""); r.Code != 404 && r.Code != 301 && r.Code != 307 {
			t.Errorf("%s: %d, want 404", u, r.Code)
		}
	}

	// A copy of the theme asks for the installed version, which is not cached for good.
	cur := "/api/v1/public/theme-assets/ocean/current/assets/light.webp"
	if r := get(cur, ""); r.Code != 200 || r.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("current: %d %v", r.Code, r.Header())
	}

	// A bad update leaves the installed pack in place.
	bad := zipOf(t, zfile{name: "theme.json", body: themeJSON("ocean")}, zfile{name: "assets/light.webp", body: []byte("not a webp at all")})
	ts.publish(t, 2, map[string][]byte{"ocean@1.1.0": bad})
	p2 := &plugins.ThemePacks{Dir: p.Dir, ListURL: p.ListURL, Keys: p.Keys, Engine: p.Engine}
	if err := p2.Install(context.Background(), "ocean"); !errors.Is(err, plugins.ErrThemePack) {
		t.Fatalf("bad update: %v", err)
	}
	if th := p2.Themes(); len(th) != 1 || th[0].Version != "1.0.0" {
		t.Fatalf("after bad update: %+v", th)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "ocean.new")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("leftover .new folder: %v", err)
	}

	// A good update swaps the folder; the old version's address is gone.
	v2 := zipOf(t, zfile{name: "theme.json", body: themeJSON("ocean")}, zfile{name: "assets/dark.webp", body: webp(300)})
	ts.publish(t, 3, map[string][]byte{"ocean@1.2.0": v2})
	l = p2.List(context.Background())
	if len(l.Packs) != 1 || !l.Packs[0].Update || l.Packs[0].Installed != "1.0.0" {
		t.Fatalf("update flag: %+v", l)
	}
	if err := p2.Install(context.Background(), "ocean"); err != nil {
		t.Fatal(err)
	}
	mux2 := http.NewServeMux()
	(&plugins.ThemePackHandlers{Packs: p2}).Routes(mux2)
	get2 := func(u string) int {
		rec := httptest.NewRecorder()
		mux2.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		return rec.Code
	}
	if get2("/api/v1/public/theme-assets/ocean/1.2.0/assets/dark.webp") != 200 || get2(base+"assets/light.webp") != 404 {
		t.Fatal("update did not swap the files")
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "ocean", "assets", "light.webp")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("old file kept after update")
	}

	rec = httptest.NewRecorder()
	mux2.ServeHTTP(rec, httptest.NewRequest("DELETE", "/api/v1/theme-packs/ocean", nil))
	if rec.Code != 200 || len(p2.Themes()) != 0 || get2("/api/v1/public/theme-assets/ocean/1.2.0/assets/dark.webp") != 404 {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "ocean")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("folder kept after remove")
	}
	if err := p2.Remove("ocean"); !errors.Is(err, plugins.ErrNotInstalled) {
		t.Fatalf("second remove: %v", err)
	}
}

func TestThemePackRules(t *testing.T) {
	theme := zfile{name: "theme.json", body: themeJSON("ocean")}
	many := []zfile{theme}
	for i := range 40 {
		many = append(many, zfile{name: "assets/f" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".webp", body: webp(20)})
	}
	big := []zfile{theme}
	for i := range 3 {
		big = append(big, zfile{name: "assets/v" + string(rune('a'+i)) + ".mp4", body: mp4(1900 << 10)})
	}
	cases := map[string][]zfile{
		"bad name":        {theme, {name: "assets/Light.webp", body: webp(20)}},
		"other type":      {theme, {name: "assets/x.png", body: webp(20)}},
		"escape":          {theme, {name: "../x.webp", body: webp(20)}},
		"absolute":        {theme, {name: "/assets/x.webp", body: webp(20)}},
		"backslash":       {theme, {name: `assets\x.webp`, body: webp(20)}},
		"deep folder":     {theme, {name: "assets/a/b/x.webp", body: webp(20)}},
		"duplicate":       {theme, {name: "assets/x.webp", body: webp(20)}, {name: "assets/x.webp", body: webp(20)}},
		"symlink":         {theme, {name: "assets/x.webp", body: []byte("/etc/passwd"), mode: fs.ModeSymlink | 0o777}},
		"too many files":  many,
		"webp too big":    {theme, {name: "assets/x.webp", body: webp(513 << 10)}},
		"mp4 too big":     {theme, {name: "assets/x.mp4", body: mp4(2<<20 + 1)}},
		"over 4 MB":       big,
		"webp magic":      {theme, {name: "assets/x.webp", body: mp4(100)}},
		"mp4 magic":       {theme, {name: "assets/x.mp4", body: webp(100)}},
		"no theme":        {{name: "assets/x.webp", body: webp(20)}},
		"theme too big":   {{name: "theme.json", body: append(themeJSON("ocean"), bytes.Repeat([]byte(" "), 9<<10)...)}},
		"not a theme":     {{name: "theme.json", body: []byte(`{"id":"ocean"}`)}},
		"built-in id":     {{name: "theme.json", body: themeJSON("holyarrs")}},
		"wrong id in pkg": {{name: "theme.json", body: themeJSON("Bad Id!")}},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			ts := newThemeServer(t)
			p := ts.packs(t)
			_, err := p.Import(context.Background(), zipOf(t, files...), true)
			if err == nil {
				t.Fatal("accepted")
			}
			if len(p.Themes()) != 0 {
				t.Fatal("installed anyway")
			}
		})
	}
	t.Run("not a zip", func(t *testing.T) {
		p := newThemeServer(t).packs(t)
		if _, err := p.Import(context.Background(), []byte("hello"), true); !errors.Is(err, plugins.ErrThemePack) {
			t.Fatal(err)
		}
	})
}

func TestThemePackDownloadChecks(t *testing.T) {
	ctx := context.Background()
	t.Run("sha mismatch", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
		ts.set("themes/ocean-1.0.0.theme", oceanPack(t, zfile{name: "assets/more.webp", body: webp(30)}))
		p := ts.packs(t)
		if err := p.Install(ctx, "ocean"); !errors.Is(err, plugins.ErrHashMismatch) {
			t.Fatalf("got %v", err)
		}
		if len(p.Themes()) != 0 {
			t.Fatal("installed")
		}
	})
	t.Run("id in pack differs from list", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 1, map[string][]byte{"glass@1.0.0": oceanPack(t)})
		if err := ts.packs(t).Install(ctx, "glass"); !errors.Is(err, plugins.ErrThemePack) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("package over 4 MB", func(t *testing.T) {
		ts := newThemeServer(t)
		huge := make([]byte, 4<<20+10)
		ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": huge})
		if err := ts.packs(t).Install(ctx, "ocean"); err == nil {
			t.Fatal("accepted")
		}
	})
	t.Run("not listed", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
		if err := ts.packs(t).Install(ctx, "matrix"); !errors.Is(err, plugins.ErrNotListed) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("wrong key", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
		p := ts.packs(t)
		other, _, _ := ed25519.GenerateKey(nil)
		p.Keys = []ed25519.PublicKey{other}
		// A plugin list key never signs for the theme list.
		p.Engine.Keys = []ed25519.PublicKey{ts.pub}
		if err := p.Install(ctx, "ocean"); !errors.Is(err, plugins.ErrListSignature) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("older list refused", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 5, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
		p := ts.packs(t)
		if err := p.Install(ctx, "ocean"); err != nil {
			t.Fatal(err)
		}
		ts.publish(t, 4, map[string][]byte{"ocean@1.1.0": oceanPack(t)})
		p2 := &plugins.ThemePacks{Dir: p.Dir, ListURL: p.ListURL, Keys: p.Keys, Engine: p.Engine}
		if err := p2.Install(ctx, "ocean"); !errors.Is(err, plugins.ErrListOlder) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("needs newer app", func(t *testing.T) {
		ts := newThemeServer(t)
		pack := oceanPack(t)
		ts.set("themes/ocean-1.0.0.theme", pack)
		l, _ := plugins.SignList(ts.priv, plugins.List{Kind: plugins.KindThemes, Counter: 1,
			Entries: []plugins.Entry{{ID: "ocean", Version: "1.0.0", SHA256: packSum(pack), MinAppVersion: "9.0.0"}}})
		ts.set("themes.json", l)
		p := ts.packs(t)
		p.Engine.AppVersion = "1.4.0"
		if rows := p.List(ctx).Packs; len(rows) != 1 || rows[0].State != "needs_app" {
			t.Fatalf("rows %+v", rows)
		}
		if err := p.Install(ctx, "ocean"); !errors.Is(err, plugins.ErrNeedsNewerApp) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("offline keeps installed and last list", func(t *testing.T) {
		ts := newThemeServer(t)
		ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
		p := ts.packs(t)
		if err := p.Install(ctx, "ocean"); err != nil {
			t.Fatal(err)
		}
		ts.srv.Close()
		p2 := &plugins.ThemePacks{Dir: p.Dir, ListURL: p.ListURL, Keys: p.Keys, Engine: p.Engine}
		l := p2.List(ctx)
		// The last list was kept on disk, so the row still has its listed version.
		if len(l.Packs) != 1 || l.Packs[0].State != "installed" || l.Packs[0].Version != "1.0.0" {
			t.Fatalf("offline list %+v", l)
		}
	})
}

func TestThemePackImport(t *testing.T) {
	ctx := context.Background()
	ts := newThemeServer(t)
	ocean := oceanPack(t)
	glass := zipOf(t, zfile{name: "theme.json", body: themeJSON("glass")})
	list := ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": ocean, "glass@1.0.0": glass})

	t.Run("bundle", func(t *testing.T) {
		p := ts.packs(t)
		p.ListURL = "" // offline: the bundle carries its own signed list
		bundle := zipOf(t, zfile{name: "themes.json", body: list}, zfile{name: "ocean-1.0.0.theme", body: ocean}, zfile{name: "glass-1.0.0.theme", body: glass})
		ids, err := p.Import(ctx, bundle, false)
		if err != nil || len(ids) != 2 {
			t.Fatalf("ids %v err %v", ids, err)
		}
		if th := p.Themes(); len(th) != 2 || th[0].Source != "bundle" {
			t.Fatalf("themes %+v", th)
		}
	})
	t.Run("bundle with a swapped pack", func(t *testing.T) {
		p := ts.packs(t)
		bundle := zipOf(t, zfile{name: "themes.json", body: list}, zfile{name: "ocean-1.0.0.theme", body: oceanPack(t, zfile{name: "x.webp", body: webp(20)})})
		if _, err := p.Import(ctx, bundle, false); !errors.Is(err, plugins.ErrHashMismatch) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("bundle signed by someone else", func(t *testing.T) {
		p := ts.packs(t)
		_, other, _ := ed25519.GenerateKey(nil)
		fake, _ := plugins.SignList(other, plugins.List{Kind: plugins.KindThemes, Counter: 9, Entries: []plugins.Entry{{ID: "ocean", Version: "1.0.0", SHA256: packSum(ocean)}}})
		if _, err := p.Import(ctx, zipOf(t, zfile{name: "themes.json", body: fake}, zfile{name: "ocean-1.0.0.theme", body: ocean}), false); !errors.Is(err, plugins.ErrListSignature) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("lone listed pack", func(t *testing.T) {
		p := ts.packs(t)
		if _, err := p.Import(ctx, ocean, false); err != nil {
			t.Fatal(err)
		}
		if th := p.Themes(); len(th) != 1 || th[0].Source != "repo" || th[0].Version != "1.0.0" {
			t.Fatalf("themes %+v", th)
		}
	})
	t.Run("lone unsigned pack needs the OK", func(t *testing.T) {
		p := ts.packs(t)
		own := zipOf(t, zfile{name: "theme.json", body: themeJSON("mine")})
		if _, err := p.Import(ctx, own, false); !errors.Is(err, plugins.ErrThemeUnsigned) {
			t.Fatalf("got %v", err)
		}
		mux := http.NewServeMux()
		(&plugins.ThemePackHandlers{Packs: p}).Routes(mux)
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "mine.theme")
		_, _ = fw.Write(own)
		_ = mw.Close()
		send := func(q string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("POST", "/api/v1/theme-packs/import"+q, bytes.NewReader(body.Bytes()))
			req.Header.Set("Content-Type", mw.FormDataContentType())
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec
		}
		if r := send(""); r.Code != http.StatusConflict {
			t.Fatalf("without OK: %d %s", r.Code, r.Body)
		}
		if r := send("?unsigned=1"); r.Code != 200 {
			t.Fatalf("with OK: %d %s", r.Code, r.Body)
		}
		if th := p.Themes(); len(th) != 1 || th[0].ID != "mine" || th[0].Source != "unsigned" {
			t.Fatalf("themes %+v", th)
		}
	})
	t.Run("import over 5 MB", func(t *testing.T) {
		p := ts.packs(t)
		mux := http.NewServeMux()
		(&plugins.ThemePackHandlers{Packs: p}).Routes(mux)
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "big.zip")
		_, _ = io.CopyN(fw, zeroReader{}, 6<<20)
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/theme-packs/import", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code < 400 || rec.Code == 200 {
			t.Fatalf("big import: %d", rec.Code)
		}
	})
}

type zeroReader struct{}

func (zeroReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestThemeListEntryFields(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	pub := priv.Public().(ed25519.PublicKey)
	ok, _ := plugins.SignList(priv, plugins.List{Kind: plugins.KindThemes, Counter: 1, Entries: []plugins.Entry{{ID: "ocean", Version: "1.0.0", SHA256: strings.Repeat("a", 64), Name: "Ocean", MinAppVersion: "1.4.0"}}})
	if _, err := plugins.VerifyList(pub, ok, plugins.KindThemes, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := plugins.VerifyList(pub, ok, plugins.KindLanguages, 0); !errors.Is(err, plugins.ErrListKind) {
		t.Fatalf("kind: %v", err)
	}
	badVer, _ := plugins.SignList(priv, plugins.List{Kind: plugins.KindThemes, Counter: 1, Entries: []plugins.Entry{{ID: "ocean", Version: "1.0.0", SHA256: strings.Repeat("a", 64), MinAppVersion: "soon"}}})
	if _, err := plugins.VerifyList(pub, badVer, plugins.KindThemes, 0); !errors.Is(err, plugins.ErrListFormat) {
		t.Fatalf("bad min_app_version: %v", err)
	}
	noHash, _ := plugins.SignList(priv, plugins.List{Kind: plugins.KindThemes, Counter: 1, Entries: []plugins.Entry{{ID: "ocean", Version: "1.0.0"}}})
	if _, err := plugins.VerifyList(pub, noHash, plugins.KindThemes, 0); !errors.Is(err, plugins.ErrListFormat) {
		t.Fatalf("no hash: %v", err)
	}
}

// The theme list carries the public numbers from stats.json next to it, as
// the plugin list does; a pack with none shows none.
func TestThemeListStats(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t), "glass@1.0.0": oceanPack(t)})
	ts.set("stats.json", []byte(`{"ocean":{"downloads":1234,"week":56,"listed":"2026-12-01"}}`))
	l := ts.packs(t).List(context.Background())
	got := map[string]plugins.ThemePackRow{}
	for _, r := range l.Packs {
		got[r.ID] = r
	}
	o := got["ocean"]
	if o.Downloads == nil || *o.Downloads != 1234 || o.Stats == nil || o.Stats.Listed != "2026-12-01" || o.Stats.Week == nil || *o.Stats.Week != 56 {
		t.Fatalf("ocean %+v %+v", o.Downloads, o.Stats)
	}
	if g := got["glass"]; g.Downloads != nil || g.Stats != nil {
		t.Fatalf("glass %+v %+v", g.Downloads, g.Stats)
	}
}

// stats.json also says who made a listed theme and what it is. Both are
// written by the theme's maker, so they are cleaned; an odd value is left out
// and costs nothing else, and a file added by hand never gets the listed name.
func TestThemeListCredit(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"mocha@1.0.0": oceanPack(t), "odd@1.0.0": oceanPack(t), "bare@1.0.0": oceanPack(t), "ocean@1.0.0": oceanPack(t)})
	ts.set("stats.json", []byte(`{"mocha":{"downloads":7,"author":" <b>Stan\u202eley</b>\n","description":"`+strings.Repeat("x", 900)+`"},
		"odd":{"downloads":8,"author":["a"],"description":5},"bare":{"downloads":9},"ocean":{"downloads":10,"author":"Somebody","description":"Theirs"}}`))
	p := ts.packs(t)
	if _, err := p.Import(context.Background(), zipOf(t, zfile{name: "theme.json", body: themeJSON("ocean")}), true); err != nil {
		t.Fatal(err)
	}
	got := map[string]plugins.ThemePackRow{}
	for _, r := range p.List(context.Background()).Packs {
		got[r.ID] = r
	}
	if m := got["mocha"]; m.Author != "bStanley/b" || len(m.Description) != 300 {
		t.Errorf("mocha: author %q, description of %d", m.Author, len(m.Description))
	}
	for id, n := range map[string]int64{"odd": 8, "bare": 9, "ocean": 10} {
		if r := got[id]; r.Author != "" || r.Description != "" || r.Downloads == nil || *r.Downloads != n {
			t.Errorf("%s: %+v", id, r)
		}
	}
}

// The theme address counts a download for every file fetched with Go's own
// User-Agent (HolyArrs-Themes, .github/shared/core.js realInstall): an install
// and an update count, a look at a theme does not.
func TestThemePreviewIsNoDownload(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
	var counted, looks atomic.Int32
	inner := ts.srv.Config.Handler
	ts.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".theme") {
			if strings.HasPrefix(r.UserAgent(), "Go-http-client/") {
				counted.Add(1)
			} else {
				looks.Add(1)
			}
		}
		inner.ServeHTTP(w, r)
	})
	p := ts.packs(t)
	if _, err := p.Preview(context.Background(), "ocean"); err != nil {
		t.Fatal(err)
	}
	if counted.Load() != 0 || looks.Load() != 1 {
		t.Fatalf("after a look: %d counted, %d looks", counted.Load(), looks.Load())
	}
	if err := p.Install(context.Background(), "ocean"); err != nil {
		t.Fatal(err)
	}
	if counted.Load() != 1 || looks.Load() != 1 {
		t.Fatalf("after an install: %d counted, %d looks", counted.Load(), looks.Load())
	}
}

func TestThemePackPreview(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
	p := ts.packs(t)
	mux := http.NewServeMux()
	(&plugins.ThemePackHandlers{Packs: p}).Routes(mux)
	get := func(u string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		return rec
	}
	base := "/api/v1/public/theme-assets/ocean/1.0.0/"
	if r := get(base + "assets/light.webp"); r.Code != 404 {
		t.Fatalf("asset before preview: %d", r.Code)
	}
	r := get("/api/v1/theme-packs/ocean/preview")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"asset_base":"`+base+`"`) || !strings.Contains(r.Body.String(), `"id":"ocean"`) {
		t.Fatalf("preview: %d %s", r.Code, r.Body)
	}
	if len(p.Themes()) != 0 {
		t.Fatal("preview installed the pack")
	}
	if r := get(base + "assets/light.webp"); r.Code != 200 || r.Body.Len() != 2000 || r.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("preview asset: %d len %d", r.Code, r.Body.Len())
	}
	for _, u := range []string{base + "theme.json", base + "assets/missing.webp", "/api/v1/public/theme-assets/ocean/0.9.0/assets/light.webp"} {
		if r := get(u); r.Code != 404 {
			t.Errorf("%s: %d, want 404", u, r.Code)
		}
	}
	if r := get("/api/v1/theme-packs/nope/preview"); r.Code != 404 {
		t.Fatalf("unlisted preview: %d", r.Code)
	}
}
