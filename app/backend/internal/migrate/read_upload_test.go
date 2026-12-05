package migrate

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A backup sent from the browser is read like a typed backup path, keeps no
// key, and leaves no copy behind; odd names, wrong files and too-big uploads
// get a plain refusal.
func TestReadUpload(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	r := webserver.NewRouter()
	h := &Handlers{Store: st, Mover: func() *Mover { return nil }, SafeMode: func() bool { return false }, Limits: Limits{MaxFile: 4 << 20}}
	h.Routes(r)
	owner := webserver.ContextWith(httptest.NewRequest("GET", "/", nil).Context(), webserver.Caller{UserID: 1, Name: "owner", Role: webserver.RoleOwner, Via: "session"})
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	send := func(query string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/migrate/read"+query, bytes.NewReader(body)).WithContext(owner)
		req.Header.Set("Content-Type", "application/octet-stream")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	zp := filepath.Join(t.TempDir(), "radarr_backup.zip")
	makeZip(t, zp, map[string][]byte{
		"radarr.db":  dbBytes(t, radarrDB()...),
		"config.xml": []byte("<Config><ApiKey>S3CR3T_CONFIG_KEY</ApiKey></Config>"),
	})
	zipBytes, err := os.ReadFile(zp)
	if err != nil {
		t.Fatal(err)
	}

	rec := send("?kind=radarr&name=radarr_backup.zip", zipBytes)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"via":"backup"`) || strings.Contains(rec.Body.String(), "S3CR3T") {
		t.Fatalf("zip upload: %d %s", rec.Code, rec.Body.String())
	}
	// A single database file is named by the upload's own name.
	rec = send("?kind=radarr&name="+`C:\Users\me\radarr.db`, dbBytes(t, radarrDB()...))
	if rec.Code != http.StatusCreated {
		t.Fatalf("db upload: %d %s", rec.Code, rec.Body.String())
	}
	// A zip of a config folder covers the folder apps too (Seerr here), and a
	// download client's one settings file reads on its own.
	seerrZip := filepath.Join(t.TempDir(), "seerr-config.zip")
	makeZip(t, seerrZip, map[string][]byte{"config/db/db.sqlite3": dbBytes(t, seerrDB(true)...), "config/settings.json": []byte(`{"main":{"apiKey":"S3CR3T_MAIN"}}`)})
	seerrBytes, err := os.ReadFile(seerrZip)
	if err != nil {
		t.Fatal(err)
	}
	if rec := send("?kind=seerr&name=seerr-config.zip", seerrBytes); rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "S3CR3T") {
		t.Fatalf("seerr config zip upload: %d %s", rec.Code, rec.Body.String())
	}
	if rec := send("?kind=sabnzbd&name=sabnzbd.ini", []byte("[misc]\nport = 8085\napi_key = S3CR3T_SAB\n")); rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "S3CR3T") {
		t.Fatalf("sabnzbd.ini upload: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct {
		name, query string
		body        []byte
		want        int
	}{
		{"no kind", "?name=a.zip", zipBytes, 400},
		{"unknown kind", "?kind=readarr&name=a.zip", zipBytes, 400},
		{"no name", "?kind=radarr", zipBytes, 400},
		{"dots", "?kind=radarr&name=..", zipBytes, 400},
		{"not a backup", "?kind=radarr&name=notes.txt", []byte("hello"), 422},
		{"empty", "?kind=radarr&name=radarr.zip", nil, 422},
		{"wrong app", "?kind=sonarr&name=radarr_backup.zip", zipBytes, 422},
		{"too big", "?kind=radarr&name=big.zip", make([]byte, 5<<20), 413},
	} {
		if rec := send(c.query, c.body); rec.Code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, rec.Code, rec.Body.String(), c.want)
		}
	}
	// Every upload is gone once its read ends.
	left, _ := filepath.Glob(filepath.Join(tmp, "holyarrs-upload-*"))
	if len(left) != 0 {
		t.Errorf("uploads left behind: %v", left)
	}
}

func TestUploadName(t *testing.T) {
	for in, want := range map[string]string{
		"radarr.zip": "radarr.zip", "/a/b/radarr.db": "radarr.db", `C:\x\settings.json`: "settings.json",
		"": "", "..": "", ".": "", "/": "", "a\x00b": "",
	} {
		if got := uploadName(in); got != want {
			t.Errorf("uploadName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Whatever name is sent, the upload lands directly inside its own folder.
func TestUploadNameStaysInFolder(t *testing.T) {
	dir := t.TempDir()
	for _, in := range []string{"../../etc/passwd", `..\..\x`, "a/../../b", "/abs/x.db", "..//", "x/..", "..%2f..%2fy", "sub/dir/f.zip"} {
		name := uploadName(in)
		if name == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if filepath.Dir(p) != filepath.Clean(dir) {
			t.Errorf("uploadName(%q) = %q leaves the folder: %s", in, name, p)
		}
	}
}
