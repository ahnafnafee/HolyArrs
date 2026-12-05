package migrate

import (
	"bytes"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// upload sends body to readUpload as file name; chunked hides the length.
func upload(t *testing.T, h *Handlers, name string, body []byte, chunked bool) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader = bytes.NewReader(body)
	if chunked {
		r = io.MultiReader(r) // no length known
	}
	req := httptest.NewRequest(http.MethodPost, ReadPath+"?kind=radarr&name="+name, r)
	if chunked {
		req.ContentLength = -1
	}
	w := httptest.NewRecorder()
	h.readUpload(w, req)
	return w
}

// leftUploads counts holyarrs-upload-* folders made since start.
func leftUploads(t *testing.T, start time.Time) int {
	t.Helper()
	found, _ := filepath.Glob(filepath.Join(os.TempDir(), "holyarrs-upload-*"))
	n := 0
	for _, p := range found {
		if fi, err := os.Stat(p); err == nil && !fi.ModTime().Before(start.Add(-time.Second)) {
			n++
		}
	}
	return n
}

// TestBigUploadCaps: only a database or a backup zip gets the database cap;
// other files keep the small one.
func TestBigUploadCaps(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	db := dbBytes(t, radarrDB()...)
	h := &Handlers{Store: st, Mover: func() *Mover { return nil }, SafeMode: func() bool { return false },
		Limits: Limits{MaxFile: int64(len(db)) / 2, MaxDB: int64(len(db)) * 4}}
	if w := upload(t, h, "config.xml", db, false); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("config.xml over the file cap: %d", w.Code)
	}
	// A real database over the file cap reads whole, sized and chunked.
	for _, chunked := range []bool{false, true} {
		if w := upload(t, h, "radarr.db", db, chunked); w.Code != http.StatusCreated {
			t.Fatalf("database over the file cap, chunked=%v: %d %s", chunked, w.Code, w.Body.String())
		}
	}
	// A zip may be as big as a database: past the upload cap it fails as a
	// backup, not as too big.
	if w := upload(t, h, "backup.zip", db, false); w.Code == http.StatusRequestEntityTooLarge {
		t.Fatal("zip under the database cap refused as too big")
	}
	if w := upload(t, h, "radarr.db", bytes.Repeat([]byte("x"), len(db)*5), true); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("database over its cap, chunked: %d", w.Code)
	}
}

// TestBigUploadNeedsRoom: a short temp folder answers 507 with the plain
// line, for a sized and a chunked body, and leaves nothing behind.
func TestBigUploadNeedsRoom(t *testing.T) {
	old := freeSpace
	defer func() { freeSpace = old }()
	freeSpace = func(string) int64 { return 1 << 20 }
	start := time.Now()
	h := &Handlers{}
	body := bytes.Repeat([]byte("x"), 300<<20) // past one roomEvery step
	for _, chunked := range []bool{false, true} {
		w := upload(t, h, "radarr.db", body, chunked)
		if w.Code != http.StatusInsufficientStorage || !strings.Contains(w.Body.String(), "free space") {
			t.Fatalf("chunked=%v: %d %s", chunked, w.Code, w.Body.String())
		}
	}
	if n := leftUploads(t, start); n != 0 {
		t.Fatalf("%d upload folders left", n)
	}
}
