package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A check reads a file that failed before again although it did not change,
// and counts one that is gone as not read without marking it missing.
func TestCheckFiles_ReadsAnUnchangedFileAgain(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	v := versionsOf(t, s, id)[0]
	rel := filepath.ToSlash(filepath.Join(v.FolderName, "Dune.Part.Two.2024.1080p.WEB-DL.mkv"))
	full := filepath.Join(lf.Path, filepath.FromSlash(rel))
	writeInspectionMP4(t, full)
	fi, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	_, _, f := currentCriteriaCopy(t, s, id, map[string]any{"inspection_status": "error", "facts_version": 5, "inspection_size": fi.Size(),
		"inspection_modified": strconv.FormatInt(fi.ModTime().UnixNano(), 10)}, false)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET relative_path = ? WHERE id = ?", rel, f.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	res, err := svc.CheckFiles(ctx, []int64{f.ID, 99999}, domain.System)
	if err != nil || len(res) != 1 || !slices.Contains(res[0].Facts, "hevc") || !strings.Contains(res[0].Reason, "resolution") || res[0].Path != full {
		t.Fatalf("check %+v %v", res, err)
	}
	if err := database.Get(ctx, s.Read(), "files", f.ID, &f); err != nil || f.MediaInfo["inspection_status"] == "error" {
		t.Fatalf("not stored: %v %v", f.MediaInfo, err)
	}
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if res, err = svc.CheckFiles(ctx, []int64{f.ID}, domain.System); err != nil || len(res) != 1 || res[0].Result != "missing" {
		t.Fatalf("gone file %+v %v", res, err)
	}
	if err := database.Get(ctx, s.Read(), "files", f.ID, &f); err != nil || f.State != "present" {
		t.Fatalf("state %s %v", f.State, err)
	}
}

// A link out of the Library folder is not followed.
func TestLibraryFile_StaysInside(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "x.flac")
	for _, p := range []string{out, filepath.Join(root, "ok.flac")} {
		if err := os.WriteFile(p, []byte("fLaC"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(out, filepath.Join(root, "link.flac")); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{"ok.flac": true, "link.flac": false, "../x.flac": false, "gone.flac": false} {
		if _, fi := libraryFile(root, rel); (fi != nil) != want {
			t.Errorf("%s: %v", rel, fi)
		}
	}
}

// A music file's codec and channels are read and stored, or why not.
func TestInspectMusic(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	_, _, f := currentCriteriaCopy(t, s, id, map[string]any{}, false)
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	flac := append([]byte("fLaC\x00\x00\x00\x22"), make([]byte, 34)...)
	flac[20] = 1 << 1 // two channels
	for name, c := range map[string]struct {
		b                               []byte
		status, codec, channels, reason string
	}{
		"a.flac": {flac, "complete", "flac", "2.0", ""},
		"b.flac": {[]byte("fLaC"), "error", "", "", "no audio header found"},
		"c.wma":  {[]byte("0000"), "unsupported", "", "", ""},
	} {
		full := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(full, c.b, 0o600); err != nil {
			t.Fatal(err)
		}
		f.MediaInfo = nil
		_, reason, err := svc.inspectMusic(ctx, full, f, domain.System)
		if err != nil || reason != c.reason {
			t.Errorf("%s: %q %v", name, reason, err)
		}
		if err := database.Get(ctx, s.Read(), "files", f.ID, &f); err != nil {
			t.Fatal(err)
		}
		str := func(k string) string { v, _ := f.MediaInfo[k].(string); return v }
		if str("inspection_status") != c.status || str("audio_codec") != c.codec || str("audio_channels") != c.channels {
			t.Errorf("%s: stored %v", name, f.MediaInfo)
		}
	}
}
