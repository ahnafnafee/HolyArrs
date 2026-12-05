package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// m4aFile writes a tiny .m4a with iTunes-style tag items: text items by
// their four-letter name, "trkn" as a number, and free-form MusicBrainz ids.
func m4aFile(t *testing.T, p string, text map[string]string, track int, mbids map[string]string) {
	t.Helper()
	box := func(kind string, body ...[]byte) []byte {
		b := bytes.Join(body, nil)
		out := make([]byte, 8, 8+len(b))
		binary.BigEndian.PutUint32(out, uint32(8+len(b)))
		copy(out[4:], kind)
		return append(out, b...)
	}
	data := func(typ byte, v []byte) []byte { return box("data", []byte{0, 0, 0, typ, 0, 0, 0, 0}, v) }
	var items [][]byte
	for k, v := range text {
		items = append(items, box(k, data(1, []byte(v))))
	}
	if track > 0 {
		items = append(items, box("trkn", data(0, []byte{0, 0, 0, byte(track), 0, 15, 0, 0})))
	}
	for k, v := range mbids {
		items = append(items, box("----", box("mean", []byte{0, 0, 0, 0}, []byte("com.apple.iTunes")),
			box("name", []byte{0, 0, 0, 0}, []byte(k)), data(1, []byte(v))))
	}
	meta := box("meta", []byte{0, 0, 0, 0}, box("hdlr", make([]byte, 25)), box("ilst", items...))
	out := bytes.Join([][]byte{box("ftyp", []byte("M4A \x00\x00\x02\x00M4A isom")), box("mdat", make([]byte, 600)),
		box("moov", box("mvhd", make([]byte, 100)), box("udta", meta))}, nil)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// #1316: tagged .m4a files whose folder and file names say nothing useful
// are matched by their tags on a rescan, like MP3 and FLAC files.
func TestReconcileFoundMusicM4A(t *testing.T) {
	svc, s, lf, slots := reconcileWorld(t)
	ctx := context.Background()
	dir := filepath.Join(lf.Path, "Reco Band", "Album", "2015 - Rip")
	for i := 1; i <= 10; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file%02d.m4a", i))
		if i <= 5 { // MusicBrainz ids only, as beets or Picard write them
			m4aFile(t, p, nil, 0, map[string]string{
				"MusicBrainz Album Id":         "f1000000-0000-4000-8000-000000000001",
				"MusicBrainz Release Group Id": "f1000000-0000-4000-8000-000000000001",
				"MusicBrainz Track Id":         fmt.Sprintf("f1000000-0000-4000-8000-%06d%06d", 1, i),
			})
		} else { // album, track number and title
			m4aFile(t, p, map[string]string{"\xa9alb": "Fifteen", "\xa9nam": fmt.Sprintf("Song Number %d", i), "aART": "Reco Band"}, i, nil)
		}
	}
	m4aFile(t, filepath.Join(dir, "file11.m4a"), nil, 0, nil) // no tags: stays unmatched

	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	linked := linkedPaths(t, s)
	for i, sid := range slots["Fifteen"][:10] {
		want := filepath.Join(dir, fmt.Sprintf("file%02d.m4a", i+1))
		if got := linked[sid]; filepath.Clean(got) != want && filepath.Base(got) != filepath.Base(want) {
			t.Errorf("track %d linked to %q, want %s", i+1, got, want)
		}
	}
	var left int
	_ = s.Read().QueryRow("SELECT count(*) FROM files WHERE origin = 'found' AND slot_ids = '[]'").Scan(&left)
	if left != 1 {
		t.Fatalf("%d found files left unmatched, want 1 (the untagged one)", left)
	}
}
