//go:build lab

package downloads

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// #1751 against the lab's real Deluge 2.2.0: a label that removes torrents at
// ratio 0, our own one-file test torrent, and a second row HolyArrs still
// follows there, so Deluge's list is empty after the removal. Deluge finishes
// the torrent (forced recheck of the payload), removes it by itself and leaves
// the file; HolyArrs must import it and end the row.
// Run in Deluge's container with the lab downloads folder at /data/downloads.
func TestLabDelugeRatioRemoval1751(t *testing.T) {
	base, pw := os.Getenv("HOLYARRS_LAB_DELUGE"), os.Getenv("HOLYARRS_LAB_DELUGE_PASSWORD")
	if base == "" || pw == "" {
		t.Skip("set HOLYARRS_LAB_DELUGE and HOLYARRS_LAB_DELUGE_PASSWORD")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	const label = "holyarrs"
	name := fmt.Sprintf("HolyArrs.Lab.1751.%d.mkv", time.Now().UnixNano())
	payload := []byte("HolyArrs disposable #1751 payload " + name + "\n")
	dir := "/data/downloads/lab1751"
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, name)) })

	d := NewDeluge(base, pw, nil)
	labels, err := d.ready(ctx)
	if err != nil {
		t.Fatalf("Deluge: %v", err)
	}
	if err := d.ensureLabel(ctx, labels, label); err != nil {
		t.Fatal(err)
	}
	opts := map[string]any{"apply_queue": true, "stop_at_ratio": true, "stop_ratio": 0.0, "remove_at_ratio": true}
	if err := d.write(ctx, "label.set_options", []any{label, opts}, nil); err != nil {
		t.Fatalf("label options: %v", err)
	}
	tor := labTorrent(name, payload)
	h, err := torrentFileHash(tor)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := d.write(ctx, "core.add_torrent_file", []any{name + ".torrent", base64.StdEncoding.EncodeToString(tor), map[string]any{"download_location": dir}}, &id); err != nil {
		t.Fatalf("add: %v", err)
	}
	t.Cleanup(func() { _ = d.Remove(context.Background(), h, false) })
	if err := d.setLabel(ctx, h, label); err != nil {
		t.Fatal(err)
	}

	// HolyArrs follows the torrent (no payload yet, so Deluge cannot finish it)
	// and another finished row on the same Downloader.
	w, m, row := onEngine(t, "deluge", d)
	if err := execSQL(w, fmt.Sprintf("UPDATE downloads SET external_id = '%s' WHERE id = %d", h, row)); err != nil {
		t.Fatal(err)
	}
	o := w.download(t, row)
	o.ID, o.ExternalID, o.State, o.SlotIDs = 0, strings.Repeat("b", 40), "finished", []int64{}
	if err := w.s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "downloads", &o, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.clock = time.Now().UTC().Add(time.Second)
	w.mu.Unlock()
	lastSeenAt(t, w, row, 0, 0) // the progress clock on the real clock too
	_, _ = m.SyncOnce(ctx)
	got := w.download(t, row)
	r0 := ""
	if got.StateReason != nil {
		r0 = *got.StateReason
	}
	t.Logf("LAB_FIRST state=%s reason=%q save=%s files=%+v", got.State, r0, got.SavePath, got.FilesSeen)
	if len(got.FilesSeen) != 1 || got.SavePath == "" {
		t.Fatalf("first sync did not read the torrent: %+v", got)
	}

	// Deluge gets the payload, finishes and removes the torrent by itself.
	if err := os.WriteFile(filepath.Join(dir, name), payload, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := d.write(ctx, "core.force_recheck", []any{[]string{h}}, nil); err != nil {
		t.Fatalf("recheck: %v", err)
	}
	start := time.Now()
	for {
		if _, err := d.Get(ctx, h); errors.Is(err, ErrNotFound) {
			break
		}
		if time.Since(start) > 90*time.Second {
			t.Fatal("Deluge did not remove the finished torrent at ratio 0")
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Logf("LAB_REMOVED by Deluge %.1fs after the recheck; file kept: %v", time.Since(start).Seconds(), exists(filepath.Join(dir, name)))

	// The last sync before the removal saw it at the end (as for the reporter).
	lastSeenAt(t, w, row, 0.999, 1)
	w.advance(2 * time.Second)
	_, _ = m.SyncOnce(ctx)
	for range missedSyncs {
		w.advance(missWindow)
		_, _ = m.SyncOnce(ctx)
	}
	got = w.download(t, row)
	reason := ""
	if got.StateReason != nil {
		reason = *got.StateReason
	}
	t.Logf("LAB_AFTER state=%s reason=%q save=%s", got.State, reason, got.SavePath)
	if got.State != "finished" {
		t.Fatalf("state %s, want finished (imported from disk)", got.State)
	}
	if err := execSQL(w, fmt.Sprintf(`INSERT INTO imports(created_at, created_by, updated_at, updated_by, download_id, from_path, kind, mode, state)
		VALUES ('t', '{}', 't', '{}', %d, '%s', 'movie', 'auto', 'done')`, row, dir)); err != nil {
		t.Fatal(err)
	}
	// An active row keeps the direct-list sync checking finished rows.
	w.advance(time.Minute)
	_, _ = m.SyncOnce(ctx)
	t.Logf("LAB_END state=%s", w.download(t, row).State)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func labTorrent(name string, payload []byte) []byte {
	piece := sha1.Sum(payload)
	info := []byte("d6:lengthi" + fmt.Sprint(len(payload)) + "e4:name")
	info = append(info, bencodeString([]byte(name))...)
	info = append(info, []byte("12:piece lengthi16384e6:pieces")...)
	info = append(info, bencodeString(piece[:])...)
	info = append(info, 'e')
	tor := []byte("d8:announce")
	tor = append(tor, bencodeString([]byte("http://127.0.0.1:9/announce"))...)
	tor = append(tor, []byte("4:info")...)
	tor = append(tor, info...)
	return append(tor, 'e')
}
