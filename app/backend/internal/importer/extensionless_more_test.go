package importer

import (
	"os"
	"path/filepath"
	"testing"
)

// candidateExt reads the container only when the name says nothing about
// the file: no extension, or a scrambled one. Real short extensions and
// part-file markers on a named video keep their own extension.
func TestCandidateExtNames(t *testing.T) {
	dir := t.TempDir()
	mkv := func(name string) string {
		p := filepath.Join(dir, name)
		sizedMKV(t, p, 1920, 1080)
		return p
	}
	text := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("just some words, not a video"), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	empty := filepath.Join(dir, "emptyfile")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, want string }{
		{mkv("fqtpWynRLEXuPhir"), ".mkv"},
		{mkv("kjladsflkjadf.adsflkjads"), ".mkv"},
		{mkv("Show.S01E02.mkv.!qB"), ".!qb"},
		{mkv("Show.S01E02.mkv.crdownload"), ".crdownload"},
		{mkv("abc.x7q"), ".x7q"},
		{text("README"), ""},
		{text("notes.longrandomext"), ".longrandomext"},
		{empty, ""},
		{"relative/fqtpWynRLEXuPhir", ""},
		{filepath.Join(dir, "missing"), ""},
	} {
		if got := candidateExt(tc.path); got != tc.want {
			t.Errorf("candidateExt(%s) = %q, want %q", filepath.Base(tc.path), got, tc.want)
		}
	}
}

// A movie download whose only file has a scrambled name, with or without
// a random extension, is imported under its proper name with ".mkv".
func TestExtensionlessMovie(t *testing.T) {
	for _, name := range []string{"fqtpWynRLEXuPhir", "kjladsflkjadf.adsflkjads"} {
		dl, lib := t.TempDir(), t.TempDir()
		folder := filepath.Join(dl, relName)
		if err := os.Mkdir(folder, 0755); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(folder, name)
		sizedMKV(t, src, 1920, 1080)
		steps := Plan([]Candidate{{Path: src, Size: 1000}}, target(lib))
		if len(steps) != 1 || steps[0].Method != "hardlink" || filepath.Ext(steps[0].TargetPath) != ".mkv" ||
			filepath.Base(steps[0].TargetPath) == name+".mkv" {
			t.Fatalf("%s: %+v", name, steps)
		}
	}
}

// The scrambled video still counts as the folder's one real video, so a
// subtitle named only by its language comes along with it.
func TestExtensionlessVideoSideFiles(t *testing.T) {
	dir := t.TempDir()
	sizedMKV(t, filepath.Join(dir, "fqtpWynRLEXuPhir"), 1920, 1080)
	if err := os.WriteFile(filepath.Join(dir, "English.srt"), []byte("1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files, real, all := sideCandidates(dir, nil)
	if real != 1 || all != 1 || len(files) != 1 || filepath.Base(files[0]) != "English.srt" {
		t.Fatalf("files %v real %d all %d", files, real, all)
	}
}

// A dotted release name without an extension keeps all of its words, and an
// audiobook with a cover picture is not taken for a video.
func TestExtensionlessNameKept(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Some.Movie.2024.1080p.WEB-DL.H264-GRP")
	sizedMKV(t, src, 1920, 1080)
	if base, ext := libraryExt(src); base != "Some.Movie.2024.1080p.WEB-DL.H264-GRP" || ext != ".mkv" {
		t.Fatalf("libraryExt = %q %q", base, ext)
	}
	if got := releaseStem(src); got != "Some.Movie.2024.1080p.WEB-DL.H264-GRP" {
		t.Fatalf("releaseStem = %q", got)
	}
	if got := releaseStem(filepath.Join(dir, "Show.S01E02.mkv")); got != "Show.S01E02" {
		t.Fatalf("releaseStem of a named video = %q", got)
	}
	book := filepath.Join(dir, "a8f7d6e5c4b3a291")
	data := append(audioMP4Box("ftyp", []byte("M4B \x00\x00\x00\x00isom")), audioMP4Box("moov", append(audioMP4Track("soun", "mp4a", "und"), audioMP4Track("vide", "jpeg", "und")...))...)
	if err := os.WriteFile(book, data, 0600); err != nil {
		t.Fatal(err)
	}
	if got := candidateExt(book); got != "" {
		t.Fatalf("audiobook with a cover = %q", got)
	}
}
