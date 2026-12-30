package subtitles

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #2679: a video replaced in place is looked at again once a rescan has read
// it, also when that rescan ran before the update to this version, and one
// look settles it.
func TestStaleFiles_VideoReplacedInPlace(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s := &Service{Store: f.st}
	video := filepath.Join(f.lib, "The Lantern (2010)", "The Lantern (2010) 1080p BluRay.mkv")
	exec := func(q string, args ...any) {
		t.Helper()
		if err := f.st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	// rescanned stores what a rescan at that time reads from the video.
	rescanned := func(at time.Time) {
		t.Helper()
		st, err := os.Stat(video)
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE files SET size = ?, media_info = json_object('inspection_size', ?, 'inspection_modified', ?), updated_at = ? WHERE id = ?`,
			st.Size(), st.Size(), strconv.FormatInt(st.ModTime().UnixNano(), 10), database.FormatTime(at), f.movieFile)
	}
	stale := func(when string, want bool) {
		t.Helper()
		ids, err := s.staleFiles(ctx, 100, nil, map[int64]bool{})
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(ids, f.movieFile) != want {
			t.Fatalf("%s: stale files %v, want the movie listed: %v", when, ids, want)
		}
	}
	look := func() {
		t.Helper()
		if _, err := s.Look(ctx, f.movieFile, domain.System); err != nil {
			t.Fatal(err)
		}
	}

	stale("never looked at, nothing wanted", false)
	look()
	rescanned(now().Add(time.Hour))
	stale("the same video read again", false)

	exec(`INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, track_index, codec, origin, state)
		SELECT updated_at, created_by, updated_at, updated_by, id, 'fr', 'built_in', 2, 'S_TEXT/UTF8', 'found', 'present' FROM files WHERE id = ?`, f.movieFile)
	if err := os.WriteFile(video, []byte("another video, without the French track"), 0o644); err != nil {
		t.Fatal(err)
	}
	stale("replaced, not rescanned yet", false)
	rescanned(now())
	stale("replaced and rescanned", true)
	// Nothing shows the old track while the look waits, or while Subtitles is off.
	var file mediafiles.File
	if err := database.Get(ctx, f.st.Read(), "files", f.movieFile, &file); err != nil {
		t.Fatal(err)
	}
	if err := AddPresent(ctx, f.st.Read(), &file); err != nil {
		t.Fatal(err)
	}
	if got := file.MediaInfo["subtitle_languages"]; got != nil {
		t.Fatalf("still shows %v", got)
	}
	look()
	stale("looked at again", false)
	var n int
	if err := f.st.Read().QueryRow("SELECT count(*) FROM subtitles WHERE file_id = ? AND place = 'built_in'", f.movieFile).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d tracks of the old video still listed (%v)", n, err)
	}

	// The same size with another modified time is another video too.
	later := time.Now().Add(-time.Hour)
	if err := os.Chtimes(video, later, later); err != nil {
		t.Fatal(err)
	}
	rescanned(now())
	stale("same size, other time", true)
	look()

	// A video that changes again after the rescan is not looked at over and over.
	if err := os.WriteFile(video, []byte("a third video"), 0o644); err != nil {
		t.Fatal(err)
	}
	look()
	stale("changed since the rescan", false)
}

// In a look-only folder a search saves nothing, but it still lists what is
// there, so the Job is done and the file is not picked again.
func TestHandleSearch_LookOnlyLooks(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s := &Service{Store: f.st}
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE library_folders SET look_only = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r := &jobs.Run{Job: jobs.Job{Subject: &domain.Subject{Type: "file", ID: f.movieFile}}}
	if err := s.handleSearch(ctx, r); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.st.Read().QueryRow("SELECT count(*) FROM subtitle_looks WHERE file_id = ?", f.movieFile).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d looks (%v), want 1", n, err)
	}
}

// A rescan of the Library asks for a look, so videos replaced in place are
// listed right after it.
func TestOnEvent_RescanQueuesLook(t *testing.T) {
	var kinds []string
	s := &Service{Enqueue: func(_ context.Context, kind string, _ *domain.Subject, _ map[string]any, _ string) error {
		kinds = append(kinds, kind)
		return nil
	}}
	s.OnEvent(domain.Event{Kind: domain.EventLibraryRescanned})
	if !slices.Equal(kinds, []string{KindLook}) {
		t.Fatalf("queued %v, want one look", kinds)
	}
}
