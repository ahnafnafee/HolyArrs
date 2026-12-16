package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The rename plan reads each folder once and looks up only the names that
// start with a video's base name. It must find the same subtitles as a full
// read of the folder: any case, VobSub pairs, flat folders, other alphabets.
func TestRenameFolderIndexFindsTheSameSubtitles(t *testing.T) {
	root := t.TempDir()
	names := []string{
		"Up.mkv", "Up.en.srt", "UP.FR.srt", "up.de.forced.srt", "Up.De.mkv", "Up.De.srt", "Up.De.fr.srt",
		"Updog.mkv", "Updog.en.srt", "Up.nl.mp4", "Up.nl.en.srt", "Up.es.idx", "Up.es.sub", "Up.it.sub",
		"Up.nfo", "Up-poster.jpg", "A.mkv", "a.en.srt", "Zed.mkv", "Zed.EN.ass",
		"Amélie.mkv", "Amélie.fr.srt", "AMÉLIE.en.srt", "İstanbul.mkv", "i̇stanbul.tr.srt",
	}
	for _, n := range names {
		body := []byte("1\n00:00:01,000 --> 00:00:02,000\nhi\n")
		if n == "Up.it.sub" {
			body = []byte{0, 1, 2, 3, 0xff}
		}
		if err := os.WriteFile(filepath.Join(root, n), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "Up.en.srt.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := len(besideSubtitles(root, "Up.mkv")); got < 3 {
		t.Fatalf("Up.mkv: %d subtitle groups on a full read, want at least 3", got)
	}
	rows := planRows{}
	for _, v := range []string{"Up.mkv", "Up.De.mkv", "Updog.mkv", "Up.nl.mp4", "A.mkv", "Zed.mkv", "Amélie.mkv", "İstanbul.mkv", "Missing.mkv"} {
		want := besideSubtitles(root, v)
		got := besideSubtitlesWith(root, v, rows.readDir)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: indexed %v, full read %v", v, got, want)
		}
	}
	if got := besideSubtitlesWith(filepath.Join(root, "gone"), "Up.mkv", rows.readDir); got != nil {
		t.Errorf("missing folder: %v", got)
	}
}
