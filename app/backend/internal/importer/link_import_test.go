package importer

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestLinkImportStagesForReview(t *testing.T) {
	world := setup(t)
	root := t.TempDir()
	h := Handlers{Deps: Deps{Store: world.s, SavePath: root}}
	link := "https://mega.nz/file/ABCDEFGH#" + strings.Repeat("a", 43)
	video := strings.Repeat("0", 4096)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Media-Filename", url.PathEscape("Dune.Part.Two.2024.1080p.WEB-DL.mkv"))
		w.Header().Set("X-Media-Size", fmt.Sprint(len(video)))
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "/file/SHORTLEN#") {
			_, _ = w.Write([]byte(video[:128]))
			return
		}
		_, _ = w.Write([]byte(video))
	}))
	defer remote.Close()
	t.Setenv("HOLYARRS_MEGA_IMPORT_URL", remote.URL)
	scan := func(value string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"link": value})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/manual-import/scan", strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		h.scanByHand(w, r)
		return w
	}
	if result := scan("https://example.org/file/ABCDEFGH#" + strings.Repeat("a", 43)); result.Code != 400 {
		t.Fatalf("unexpected response to non-MEGA link: %d", result.Code)
	}
	result := scan(link)
	var got ByHandScan
	if err := json.Unmarshal(result.Body.Bytes(), &got); err != nil || result.Code != 200 || len(got.Files) != 1 || got.Files[0].Guess.SlotID != world.slotID {
		t.Fatalf("scan: %d %s %v", result.Code, result.Body.String(), err)
	}
	if data, err := os.ReadFile(got.Files[0].Path); err != nil || string(data) != video {
		t.Fatalf("staged file differs: %v", err)
	}
	if result := scan(strings.Replace(link, "ABCDEFGH", "SHORTLEN", 1)); result.Code != 502 {
		t.Fatalf("truncated download: %d %s", result.Code, result.Body.String())
	}
	if dirs, err := os.ReadDir(root); err != nil || len(dirs) != 1 {
		t.Fatalf("partial transfer was not cleaned up: %v %v", dirs, err)
	}
}
