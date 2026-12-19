package downloads

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Decypharr answers like qBittorrent but keeps a single file in a folder named
// after the torrent and reports a content path without a trailing slash (#2436).
// The import must open the real file, and a stock qBittorrent single file (its
// content path is the file) must still be found where it is.
func TestQbitDecypharrSingleFileIsFound(t *testing.T) {
	const size = 8 << 20
	cases := []struct{ name, folder, file string }{
		{"decypharr same-name folder", "Big_Buck_Bunny_1080p", "Big_Buck_Bunny_1080p.mkv"},
		{"decypharr torrent-name folder", "Big Buck Bunny (2008) 1080p", "bbb_1080p.mkv"},
		{"stock qbittorrent single file", "", "Example.2026.1080p.WEB.mkv"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			save := filepath.Join(t.TempDir(), "holyarrs")
			dir := filepath.Join(save, c.folder)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, c.file), make([]byte, size), 0o644); err != nil {
				t.Fatal(err)
			}
			content := filepath.Join(save, c.folder)
			if c.folder == "" {
				content = filepath.Join(save, c.file)
			}
			hash := fmt.Sprintf("%040d", i+1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/torrents/info":
					fmt.Fprintf(w, `[{"hash":%q,"name":%q,"category":"holyarrs","state":"pausedUP","progress":1,"size":%d,`+
						`"save_path":%q,"content_path":%q}]`, hash, c.file, size, save, content)
				case "/api/v2/torrents/files":
					fmt.Fprintf(w, `[{"index":0,"name":%q,"size":%d,"progress":1}]`, c.file, size)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			j, err := NewQbittorrentKey(srv.URL, "a-key", srv.Client()).Get(context.Background(), hash)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if len(j.Files) != 1 {
				t.Fatalf("files %q", fileNames(j.Files))
			}
			got := filepath.Join(j.SavePath, filepath.FromSlash(j.Files[0].Name))
			fi, err := os.Stat(got)
			if err != nil || fi.IsDir() || fi.Size() != size {
				t.Fatalf("the import would read %s: %v", got, err)
			}
		})
	}
}
