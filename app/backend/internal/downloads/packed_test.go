package downloads

import (
	"context"
	"database/sql"
	"testing"
)

func neverPackedOn(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Store.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE pick_rules SET body = json_insert(body, '$.never[#]', 'packed')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestPackedTorrentDropped: with "packed" in Never, a torrent whose
// file list shows the video only inside an archive fails before it downloads,
// is turned down and the Slot searches again.
func TestPackedTorrentDropped(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	neverPackedOn(t, m)
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"progress": 0.01, "state": "downloading"})
	w.fake.files[hash] = []map[string]any{
		{"name": "Dune/dune.part.two.rar", "size": int64(2 << 30)},
		{"name": "Dune/dune.part.two.r00", "size": int64(2 << 30)},
		{"name": "Dune/dune.nfo", "size": 900},
	}
	_, _ = m.SyncOnce(context.Background())
	wantFailedPath(t, w, id, "packed in a RAR, ZIP or 7z archive", true)
}

// Without the rule, the same big archive set downloads to be unpacked on import.
func TestPackedTorrentKeptWhenOff(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"progress": 0.01, "state": "downloading"})
	w.fake.files[hash] = []map[string]any{{"name": "Dune/dune.part.two.rar", "size": int64(4 << 30)}}
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed without the rule: %v", *d.StateReason)
	}
}

// A real video beside an archive (extras, subs) is not packed.
func TestPackedTorrentWithVideoKept(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	neverPackedOn(t, m)
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"progress": 0.01, "state": "downloading"})
	w.fake.files[hash] = []map[string]any{
		{"name": "Dune/Dune.Part.Two.2024.1080p.mkv", "size": int64(4 << 30)},
		{"name": "Dune/Subs.rar", "size": 300000},
	}
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State == "failed" {
		t.Fatalf("failed with a real video: %v", *d.StateReason)
	}
}

func TestPackedOnly(t *testing.T) {
	cases := []struct {
		files []File
		want  bool
	}{
		{nil, false},
		{[]File{{Name: "a.rar", Size: 5 << 30}}, true},
		{[]File{{Name: "a.7z", Size: 5 << 30}, {Name: "a.nfo", Size: 10}}, true},
		{[]File{{Name: "a.zip", Size: 5 << 30}}, true},
		{[]File{{Name: "a.r00", Size: 1 << 30}, {Name: "a.r01", Size: 1 << 30}}, true},
		{[]File{{Name: "a.mkv", Size: 4 << 30}, {Name: "subs.rar", Size: 1 << 20}}, false},
		{[]File{{Name: "a.mkv", Size: 4 << 30}}, false},
		{[]File{{Name: "sample.mkv", Size: 10 << 20}, {Name: "a.rar", Size: 4 << 30}}, true},
		{[]File{{Name: "a.nfo", Size: 10}}, false},
	}
	for i, c := range cases {
		if got := packedOnly(c.files); got != c.want {
			t.Errorf("case %d: %v want %v", i, got, c.want)
		}
	}
}

func TestTorrentFileNames(t *testing.T) {
	multi := []byte("d4:infod5:filesld6:lengthi100e4:pathl3:sub5:a.rareed6:lengthi5e4:pathl5:b.nfoeee4:name4:Dune12:piece lengthi1eee")
	got := torrentFileNames(multi)
	if len(got) != 2 || got[0].Name != "Dune/sub/a.rar" || got[0].Size != 100 || got[1].Name != "Dune/b.nfo" {
		t.Fatalf("multi: %+v", got)
	}
	single := []byte("d4:infod6:lengthi7e4:name5:x.mkveee")
	if got := torrentFileNames(single); len(got) != 1 || got[0].Name != "x.mkv" || got[0].Size != 7 {
		t.Fatalf("single: %+v", got)
	}
	if torrentFileNames([]byte("not a torrent")) != nil {
		t.Fatal("garbage gave files")
	}
}
