package downloads

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestLabMoveReplaced moves a real torrent in the lab qBittorrent once its
// Library file is replaced (#1068). The torrent is a magnet that never finds
// peers: qBittorrent holds it, so its category can change, and nothing downloads.
func TestLabMoveReplaced(t *testing.T) {
	key := os.Getenv("HOLYARRS_LAB_QBIT_KEY")
	if key == "" {
		t.Skip("HOLYARRS_LAB_QBIT_KEY not set (run through labctl qbt-apikey)")
	}
	ctx := context.Background()
	q := NewQbittorrentKey("http://127.0.0.1:18708", key, nil)
	h := strings.Repeat("6", 40)
	if _, err := q.Add(ctx, AddRequest{URL: "magnet:?xt=urn:btih:" + h + "&dn=holyarrs-1068-labtest", Category: "holyarrs", InfoHash: h}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = q.Remove(ctx, h, true) }()
	for i := 0; i < 20; i++ {
		if _, err := q.Get(ctx, h); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	w, m, id, _ := replacedDownload(t, "Dune (2024)/Dune.mkv")
	if err := execSQL(w, `UPDATE downloads SET external_id = '`+h+`'`); err != nil {
		t.Fatal(err)
	}
	m.Engine = func(domain.Downloader) (Engine, error) { return q, nil }
	m.Forget(w.download(t, id).DownloaderID)
	m.MoveReplaced(ctx, replRoot, "Dune (2024)/Dune.mkv")
	j, err := q.Get(ctx, h)
	if err != nil || j.Category != "holyarrs-old" {
		t.Fatalf("category %q, %v", j.Category, err)
	}
	if countEvents(t, w, "download_changed", id) != 1 {
		t.Fatal("no History line")
	}
	t.Logf("lab qBittorrent: torrent moved holyarrs -> %s", j.Category)
}
