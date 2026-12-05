//go:build lab

package downloads

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestLabPackWindowMagnet runs a season pack magnet through Grab and the poll
// against a real qBittorrent (HOLYARRS_LAB_PACK_QBIT) that can reach a seeder
// of the test pack HOLYARRS_LAB_PACK_HASH (four 16 MiB episodes and an nfo).
// Only the window's two episodes may download.
func TestLabPackWindowMagnet(t *testing.T) {
	base, h := os.Getenv("HOLYARRS_LAB_PACK_QBIT"), os.Getenv("HOLYARRS_LAB_PACK_HASH")
	if base == "" || h == "" {
		t.Skip("HOLYARRS_LAB_PACK_QBIT and HOLYARRS_LAB_PACK_HASH not set")
	}
	w, m, slots := packWindowWorld(t, false)
	ctx := context.Background()
	magnet := "magnet:?xt=urn:btih:" + h + "&tr=" + os.Getenv("HOLYARRS_LAB_PACK_TRACKER")
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE releases SET link_ref = ?, info_hash = ? WHERE id = ?", magnet, h, w.relID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloaders SET url = ?", base)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	q := NewQbittorrent(base, nil)
	defer func() { _ = q.Remove(context.Background(), h, true) }()
	id, gerr := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err := gerr; err != nil {
		t.Fatal(err)
	}
	var d domain.Download
	for end := time.Now().Add(150 * time.Second); ; {
		if _, err := m.SyncOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if d = w.download(t, id); len(d.PackFiles) > 0 || d.State == "failed" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("no files chosen: state %s", d.State)
		}
		time.Sleep(time.Second)
	}
	if d.State == "failed" {
		t.Fatalf("failed: %v", *d.StateReason)
	}
	time.Sleep(25 * time.Second)
	if j, err := q.Get(ctx, h); err == nil {
		t.Logf("qBittorrent: state %s, detail %q, path %q", j.State, j.Detail, j.SavePath)
	}
	files, err := q.TorrentFiles(ctx, h)
	if err != nil {
		t.Fatal(err)
	}
	var got []float64
	for _, f := range files {
		got = append(got, f.Progress)
	}
	t.Logf("slots %v, pack %d files, file progress %v", d.SlotIDs, len(d.PackFiles), got)
	for i, f := range files {
		if on := i < 2; on != (f.Progress == 1) && f.Size > 1000 {
			t.Errorf("file %d %s: progress %v, want on=%v", i, f.Name, f.Progress, on)
		}
	}
	_ = slots
}
